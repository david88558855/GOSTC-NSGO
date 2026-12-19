package service

import (
	"errors"
	"gostc-sub/internal/common"
	rpcService "gostc-sub/internal/service"
	"gostc-sub/webui/backend/global"
	"gostc-sub/webui/backend/model"
)

type UpdateReq struct {
	Name    string `binding:"required" json:"name"`
	Address string `binding:"required" json:"address"`
	Tls     int    `binding:"required" json:"tls"`
	Key     string `binding:"required" json:"key"`
	// OldKey 是修改前的密钥。为空表示 key 未变；
	// 非空且与 Key 不同时，把原记录从旧 key 迁移到新 key。
	OldKey    string `json:"oldKey"`
	AutoStart int    `json:"autoStart"`
}

func (*service) Update(req UpdateReq) error {
	oldKey := req.OldKey
	if oldKey == "" {
		oldKey = req.Key
	}
	if _, ok := global.ClientFS.Get(oldKey); !ok {
		return errors.New("客户端不存在，可能已被删除")
	}
	if rpcService.State.Get(rpcService.ClientStateKey(oldKey)) {
		return errors.New("客户端正在运行中，请停止运行后修改")
	}
	if oldKey != req.Key {
		if _, ok := global.ClientFS.Get(req.Key); ok {
			return errors.New("密钥已被其它客户端使用")
		}
	}
	// 先在存储里改名（保持原顺序），再写新内容。
	if oldKey != req.Key {
		if err := global.ClientFS.Rename(oldKey, req.Key); err != nil {
			return err
		}
	}
	if err := global.ClientFS.Update(req.Key, model.Client{
		Key:       req.Key,
		Name:      req.Name,
		Address:   req.Address,
		Tls:       req.Tls,
		AutoStart: req.AutoStart,
	}); err != nil {
		return err
	}
	if old, ok := global.ClientMap.LoadAndDelete(oldKey); ok {
		old.(rpcService.Service).Stop()
	}
	generate := common.NewGenerateUrl(req.Tls == 1, req.Address)
	client := rpcService.NewClient(generate, req.Key)
	global.ClientMap.Store(req.Key, client)
	return nil
}
