package config

import (
	"encoding/json"
	"errors"
	"os"
)

type Config struct {
    AppID                string `json:"appid"`
    AccessToken          string `json:"access_token"`
    AccessKeyID          string `json:"access_key_id"`
    SecretAccessKey      string `json:"secret_access_key"`
    VoiceType            string `json:"voice_type"`
    Cluster              string `json:"cluster"`
    Endpoint             string `json:"endpoint"`
    Encoding             string `json:"encoding"`
    VoiceCloneResourceID string `json:"voice_clone_resource_id"`
    WechatMchID          string `json:"wechat_mchid"`
    WechatAppID          string `json:"wechat_appid"`
    WechatSerial         string `json:"wechat_serial"`
    WechatPrivateKeyPath string `json:"wechat_private_key_path"`
    WechatNotifyURL      string `json:"wechat_notify_url"`
    WechatAPIv3Key       string `json:"wechat_apiv3_key"`
    PriceTTSPer10kCents  int    `json:"price_tts_per_10k_cents"`
    PriceClonePer10kCents int   `json:"price_clone_per_10k_cents"`
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.Endpoint == "" {
		c.Endpoint = "wss://openspeech.bytedance.com/api/v1/tts/ws_binary"
	}
	if c.Encoding == "" {
		c.Encoding = "wav"
	}
    if c.AppID == "" || c.AccessToken == "" {
        return nil, errors.New("appid/access_token required in config")
    }
    if c.AccessKeyID == "" || c.SecretAccessKey == "" {
        // optional for OpenAPI status list; keep empty without failing
    }
    if c.PriceTTSPer10kCents == 0 {
        c.PriceTTSPer10kCents = 300
    }
    if c.PriceClonePer10kCents == 0 {
        c.PriceClonePer10kCents = 300
    }
    return &c, nil
}
