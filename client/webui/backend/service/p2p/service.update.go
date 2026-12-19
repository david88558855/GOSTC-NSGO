package service

import (
	"errors"
	"gostc-sub/internal/common"
	service2 "gostc-sub/internal/service"
	service3 "gostc-sub/internal/service/visitor"
	"gostc-sub/pkg/utils"
	"gostc-sub/webui/backend/global"
	"gostc-sub/webui/backend/model"
	"strconv"
)

type UpdateReq struct {
	Name string `binding:"required" json:"name"`
	Key  string `binding:"required" json:"key"`
	// OldKey 是修改前的密钥。为空表示 key 未变；
	// 非空且与 Key 不同时，把原记录从旧 key 迁移到新 key。
	OldKey    string `json:"oldKey"`
	Bind      string `json:"bind"`
	Port      string `binding:"required" json:"port"`
	Tls       int    `binding:"required" json:"tls"`
	Address   string `binding:"required" json:"address"`
	AutoStart int    `json:"autoStart"`
}

func (*service) Update(req UpdateReq) error {
	if !utils.ValidatePort(req.Port) {
		return errors.New("本地端口格式错误")
	}
	port, err := strconv.Atoi(req.Port)
	if err != nil {
		return errors.New("端口格式错误")
	}
	oldKey := req.OldKey
	if oldKey == "" {
		oldKey = req.Key
	}
	if _, ok := global.P2PFS.Get(oldKey); !ok {
		return errors.New("P2P隧道不存在，可能已被删除")
	}
	if service2.State.Get(service2.P2PStateKey(oldKey)) {
		return errors.New("P2P隧道正在运行中，请停止运行后修改")
	}
	if oldKey != req.Key {
		if _, ok := global.P2PFS.Get(req.Key); ok {
			return errors.New("密钥已被其它P2P隧道使用")
		}
	}
	if err := utils.IsUse(req.Bind, port); err != nil {
		return err
	}
	if oldKey != req.Key {
		if err := global.P2PFS.Rename(oldKey, req.Key); err != nil {
			return err
		}
	}
	if err := global.P2PFS.Update(req.Key, model.P2P{
		Key:       req.Key,
		Name:      req.Name,
		Bind:      req.Bind,
		Port:      req.Port,
		Address:   req.Address,
		Tls:       req.Tls,
		AutoStart: req.AutoStart,
	}); err != nil {
		return err
	}
	if old, ok := global.P2PMap.LoadAndDelete(oldKey); ok {
		old.(service2.Service).Stop()
	}
	generate := common.NewGenerateUrl(req.Tls == 1, req.Address)
	p2p := service3.NewP2P(generate, req.Key, req.Bind, port)
	global.P2PMap.Store(req.Key, p2p)
	return nil
}
