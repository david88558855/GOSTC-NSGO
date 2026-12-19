package fs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FsStorage 有序存储接口
type FsStorage interface {
	Insert(key string, value interface{}) error
	Update(key string, value interface{}) error
	Delete(key string) error
	Get(key string) (interface{}, bool)
	List() []KeyValuePair
	ListKeys() []string
	SetAutoPersistInterval(interval time.Duration)
	PersistNow() error
}

// KeyValuePair 键值对结构
type KeyValuePair struct {
	Key   string
	Value interface{}
}

// FileStorage 有序内存文件存储实现
type FileStorage struct {
	data              []KeyValuePair // 保持顺序的切片
	index             map[string]int // 快速查找索引
	filename          string
	mu                sync.RWMutex
	autoPersistTicker *time.Ticker
	stopChan          chan struct{}
	persistInterval   time.Duration
	dirty             bool
}

// NewFileStorage 创建有序存储实例
func NewFileStorage(filename string) (*FileStorage, error) {
	storage := &FileStorage{
		data:            make([]KeyValuePair, 0),
		index:           make(map[string]int),
		filename:        filename,
		stopChan:        make(chan struct{}),
		persistInterval: 0,
		dirty:           false,
	}

	if err := storage.loadFromFile(); err != nil {
		if !os.IsNotExist(err) {
			// 文件在但读不出来（被截断、写坏、不是 JSON）：不能因此让整个应用起不来。
			// 把坏文件挪到一边留作排查，然后从空存储开始，用户可以重新添加服务。
			broken := storage.filename + ".corrupt"
			if rerr := os.Rename(storage.filename, broken); rerr == nil {
				fmt.Printf("storage %s is unreadable (%v); moved it to %s and started empty\n",
					storage.filename, err, broken)
			} else {
				fmt.Printf("storage %s is unreadable (%v); started empty\n", storage.filename, err)
			}
		}
	}

	return storage, nil
}

// 从文件加载数据
func (m *FileStorage) loadFromFile() error {
	file, err := os.ReadFile(m.filename)
	if err != nil {
		return err
	}
	// 空文件按空存储处理：崩溃时可能留下 0 字节的文件。
	if len(bytes.TrimSpace(file)) == 0 {
		return nil
	}

	// 临时结构体用于加载
	var tempData []KeyValuePair
	decoder := json.NewDecoder(bytes.NewReader(file))
	if err := decoder.Decode(&tempData); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.data = tempData
	// 重建索引
	m.index = make(map[string]int)
	for i, pair := range m.data {
		m.index[pair.Key] = i
	}

	return nil
}

// SetAutoPersistInterval 设置自动持久化间隔
func (m *FileStorage) SetAutoPersistInterval(interval time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.autoPersistTicker != nil {
		m.autoPersistTicker.Stop()
		close(m.stopChan)
		m.autoPersistTicker = nil
		m.stopChan = make(chan struct{})
	}

	m.persistInterval = interval

	if interval > 0 {
		// 协程只看自己这一份 ticker 与 stop：Close 之后字段会被清空，
		// 再去读 m.autoPersistTicker 就是空指针。
		ticker := time.NewTicker(interval)
		stop := m.stopChan
		m.autoPersistTicker = ticker
		go func() {
			for {
				select {
				case <-ticker.C:
					m.mu.Lock()
					if m.dirty {
						if err := m.persist(); err != nil {
							fmt.Printf("Auto persist failed: %v\n", err)
						} else {
							m.dirty = false
						}
					}
					m.mu.Unlock()
				case <-stop:
					return
				}
			}
		}()
	}
}

// Insert 插入新对象
func (m *FileStorage) Insert(key string, value interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.index[key]; exists {
		return fmt.Errorf("key %s already exists", key)
	}

	m.data = append(m.data, KeyValuePair{Key: key, Value: value})
	m.index[key] = len(m.data) - 1
	m.dirty = true

	return m.maybePersist()
}

// Update 更新现有对象
func (m *FileStorage) Update(key string, value interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx, exists := m.index[key]
	if !exists {
		return fmt.Errorf("key %s not found", key)
	}

	m.data[idx].Value = value
	m.dirty = true

	return m.maybePersist()
}

// Rename 把键 oldKey 改名为 newKey，值不变、顺序不变。
// 已存在 oldKey 时新键不能与已有键冲突；oldKey 不存在时报错。
func (m *FileStorage) Rename(oldKey, newKey string) error {
	if oldKey == newKey {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	idx, exists := m.index[oldKey]
	if !exists {
		return fmt.Errorf("key %s not found", oldKey)
	}
	if newKey == "" {
		return fmt.Errorf("new key is empty")
	}
	if _, occupied := m.index[newKey]; occupied {
		return fmt.Errorf("key %s already exists", newKey)
	}
	m.data[idx].Key = newKey
	delete(m.index, oldKey)
	m.index[newKey] = idx
	m.dirty = true
	return m.maybePersist()
}

// Delete 删除对象
func (m *FileStorage) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx, exists := m.index[key]
	if !exists {
		return fmt.Errorf("key %s not found", key)
	}

	// 从切片中删除
	m.data = append(m.data[:idx], m.data[idx+1:]...)
	// 从索引中删除
	delete(m.index, key)
	// 更新索引中受影响的位置
	for i := idx; i < len(m.data); i++ {
		m.index[m.data[i].Key] = i
	}
	m.dirty = true

	return m.maybePersist()
}

// maybePersist 根据配置决定是否持久化
func (m *FileStorage) maybePersist() error {
	if m.persistInterval == 0 {
		return m.persist()
	}
	return nil
}

// Get 获取单个对象
func (m *FileStorage) Get(key string) (interface{}, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	idx, exists := m.index[key]
	if !exists {
		return nil, false
	}
	return m.data[idx].Value, true
}

// List 获取所有对象(按插入顺序)
func (m *FileStorage) List() []KeyValuePair {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// 返回副本
	result := make([]KeyValuePair, len(m.data))
	copy(result, m.data)
	return result
}

// ListKeys 获取所有键(按插入顺序)
func (m *FileStorage) ListKeys() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	keys := make([]string, len(m.data))
	for i, pair := range m.data {
		keys[i] = pair.Key
	}
	return keys
}

// PersistNow 立即持久化到磁盘
func (m *FileStorage) PersistNow() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.dirty {
		return nil
	}

	if err := m.persist(); err != nil {
		return err
	}
	m.dirty = false
	return nil
}

// persist 内部持久化方法：先写临时文件再原子改名，
// 中途被杀掉也不会留下半截 JSON 把配置写坏。
func (m *FileStorage) persist() error {
	marshal, err := json.Marshal(m.data)
	if err != nil {
		return err
	}
	dir := filepath.Dir(m.filename)
	tmp, err := os.CreateTemp(dir, filepath.Base(m.filename)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()
	if _, err := tmp.Write(marshal); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, m.filename)
}

// Close 关闭存储。可以重复调用。
func (m *FileStorage) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.autoPersistTicker != nil {
		m.autoPersistTicker.Stop()
		close(m.stopChan)
		m.autoPersistTicker = nil
		m.stopChan = make(chan struct{})
	}

	if m.dirty {
		if err := m.persist(); err != nil {
			fmt.Printf("Failed to persist on close: %v\n", err)
		}
		m.dirty = false
	}
}
