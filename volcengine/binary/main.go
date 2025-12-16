package main

import (
    "context"
    "encoding/json"
    "flag"
    "fmt"
    "net/http"
    "os"
    "protocols"
    "protocols/config"
    "strings"

	"github.com/golang/glog"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var (
	flagAppid       = flag.String("appid", "", "appid")
	flagAccessToken = flag.String("access_token", "", "access_token")
	flagVoiceType   = flag.String("voice_type", "", "voice_type")
	flagCluster     = flag.String("cluster", "", "cluster")
	flagText        = flag.String("text", "", "text")
	flagEncoding    = flag.String("encoding", "wav", "encoding")
	flagEndpoint    = flag.String("endpoint", "wss://openspeech.bytedance.com/api/v1/tts/ws_binary", "endpoint")
)

func VoiceToCluster(voice string) string {
	if strings.HasPrefix(voice, "S_") {
		return "volcano_icl"
	}
	return "volcano_tts"
}

func main() {
    flag.Set("v", "3")
    flag.Set("logtostderr", "true")
    flag.Parse()

    var cfg *config.Config
    if c, err := config.Load("config.json"); err == nil {
        cfg = c
    }

    appid := *flagAppid
    if appid == "" && cfg != nil {
        appid = cfg.AppID
    }
    token := *flagAccessToken
    if token == "" && cfg != nil {
        token = cfg.AccessToken
    }
    voice := *flagVoiceType
    if voice == "" && cfg != nil {
        voice = cfg.VoiceType
    }
    endpoint := *flagEndpoint
    if endpoint == "" && cfg != nil {
        endpoint = cfg.Endpoint
    }
    encoding := *flagEncoding
    if encoding == "" && cfg != nil {
        encoding = cfg.Encoding
    }
    cluster := *flagCluster
    if cluster == "" {
        if cfg != nil && cfg.Cluster != "" {
            cluster = cfg.Cluster
        } else {
            cluster = VoiceToCluster(voice)
        }
    }

    header := http.Header{}
    header.Set("Authorization", fmt.Sprintf("Bearer;%s", token))
    // ----------------dial server----------------
    conn, r, err := websocket.DefaultDialer.DialContext(context.Background(), endpoint, header)
	if err != nil {
		glog.Exit(r, err)
	}
	defer conn.Close()
	glog.Info("Connection established, Logid:", r.Header.Get("x-tt-logid"))

    request := map[string]any{
        "app": map[string]any{
            "appid":   appid,
            "token":   token,
            "cluster": cluster,
        },
        "user": map[string]any{
            "uid": uuid.New().String(),
        },
        "audio": map[string]any{
            "voice_type": voice,
            "encoding":   encoding,
        },
        "request": map[string]any{
            "reqid":          uuid.New().String(),
            "text":           *flagText,
            "operation":      "submit",
            "with_timestamp": "1",
            "extra_param": func() string {
                str, _ := json.Marshal(map[string]any{
                    "disable_markdown_filter": false,
                })
                return string(str)
            }(),
        },
    }
	payload, err := json.Marshal(request)
	if err != nil {
		glog.Exit(err)
	}
	// ----------------send text----------------
	if err := protocols.FullClientRequest(conn, payload); err != nil {
		glog.Exit(err)
	}
	// ----------------wait for result----------------
	var audio []byte
	for {
		msg, err := protocols.ReceiveMessage(conn)
		if err != nil {
			glog.Exit(err)
		}
		switch msg.MsgType {
		case protocols.MsgTypeFrontEndResultServer:
		case protocols.MsgTypeAudioOnlyServer:
			audio = append(audio, msg.Payload...)
		default:
			glog.Exit(msg)
		}
		if msg.MsgType == protocols.MsgTypeAudioOnlyServer && msg.Sequence < 0 {
			break
		}
	}
	if len(audio) == 0 {
		glog.Exit("audio is empty")
	}
	fileName := voice + "." + string(encoding)
	if err := os.WriteFile(fileName, audio, 0644); err != nil {
		glog.Exit(err)
	}
	glog.Infof("audio received: %d, saved to %s", len(audio), fileName)
}
