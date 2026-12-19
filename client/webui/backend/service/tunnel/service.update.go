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
	if _, ok := global.TunnelFS.Get(oldKey); !ok {
		return errors.New("私有隧道不存在，可能已被删除")
	}
	if service2.State.Get(service2.TunnelStateKey(oldKey)) {
		return errors.New("私有隧道正在运行中，请停止运行后修改")
	}
	if oldKey != req.Key {
		if _, ok := global.TunnelFS.Get(req.Key); ok {
			return errors.New("密钥已被其它私有隧道使用")
		}
	}
	if err := utils.IsUse(req.Bind, port); err != nil {
		return err
	}
	if oldKey != req.Key {
		if err := global.TunnelFS.Rename(oldKey, req.Key); err != nil {
			return err
		}
	}
	if err := global.TunnelFS.Update(req.Key, model.Tunnel{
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
	if old, ok := global.TunnelMap.LoadAndDelete(oldKey); ok {
		old.(service2.Service).Stop()
	}
	generate := common.NewGenerateUrl(req.Tls == 1, req.Address)
	tunnel := service3.NewTunnel(generate, req.Key, req.Bind, port)
	global.TunnelMap.Store(req.Key, tunnel)
	return nil
}
