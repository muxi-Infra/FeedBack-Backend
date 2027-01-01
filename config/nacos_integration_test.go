package config

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"net"
	"net/url"
	"os"
	"strconv"
	"testing"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

// TestNacosConfigIntegration publishes a disposable fixture to an isolated,
// authenticated Nacos server, then uses the application's actual config loader.
func TestNacosConfigIntegration(t *testing.T) {
	addr := os.Getenv("NACOS_INTEGRATION_ADDR")
	if addr == "" {
		t.Skip("set NACOS_INTEGRATION_ADDR, NACOS_INTEGRATION_NAMESPACE, NACOS_INTEGRATION_USERNAME and NACOS_INTEGRATION_PASSWORD for an isolated Nacos server")
	}
	host, portText, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		t.Fatal("integration address must be 127.0.0.1:<port>")
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		t.Fatal("invalid integration port")
	}
	namespace := os.Getenv("NACOS_INTEGRATION_NAMESPACE")
	username := os.Getenv("NACOS_INTEGRATION_USERNAME")
	password := os.Getenv("NACOS_INTEGRATION_PASSWORD")
	if namespace == "" || namespace == "public" || username == "" || password == "" {
		t.Fatal("use a dedicated non-public namespace and provide integration credentials")
	}

	// Both application loaders use relative SDK cache paths. Keep their
	// files isolated and prevent accidental fallback to a local app config.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})

	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	group := "DOT_SDK_FEEDBACK_" + hex.EncodeToString(nonce[:])
	dataID := "feedback-" + hex.EncodeToString(nonce[:]) + ".yaml"
	fixture, err := clients.NewConfigClient(vo.NacosClientParam{
		ServerConfigs: []constant.ServerConfig{{IpAddr: host, Port: port, Scheme: "http"}},
		ClientConfig: &constant.ClientConfig{
			NamespaceId:         namespace,
			Username:            username,
			Password:            password,
			TimeoutMs:           5000,
			NotLoadCacheAtStart: true,
			CacheDir:            t.TempDir(),
			LogDir:              t.TempDir(),
		},
	})
	if err != nil {
		t.Fatalf("create fixture client: %v", err)
	}
	t.Cleanup(fixture.CloseClient)
	param := vo.ConfigParam{DataId: dataID, Group: group}
	t.Cleanup(func() {
		if ok, err := fixture.DeleteConfig(param); err != nil || !ok {
			t.Errorf("delete integration fixture: success=%t error=%v", ok, err)
		}
	})
	param.Content = "client:\n  appID: integration-app\n  appSecret: integration-secret\n"
	if ok, err := fixture.PublishConfig(param); err != nil || !ok {
		t.Fatalf("publish integration fixture: success=%t error=%v", ok, err)
	}

	query := url.Values{
		"namespace": {namespace},
		"username":  {username},
		"password":  {password},
		"group":     {group},
		"dataId":    {dataID},
	}
	t.Setenv("NACOSDSN", addr+"?"+query.Encode())
	// parseNacosDSN defines its own CLI flag; isolate the test flags so
	// repeated test runs do not add the flag to the testing framework.
	originalFlags, originalArgs := flag.CommandLine, os.Args
	flag.CommandLine = flag.NewFlagSet("feedback-integration", flag.ContinueOnError)
	os.Args = []string{originalArgs[0]}
	t.Cleanup(func() { flag.CommandLine, os.Args = originalFlags, originalArgs })
	originalVP := vp
	t.Cleanup(func() { vp = originalVP })

	if err := InitNacos(); err != nil {
		t.Fatalf("load application config: %v", err)
	}
	config := NewClientConfig()
	if config.AppID != "integration-app" || config.AppSecret != "integration-secret" {
		t.Fatal("application did not load the published client config")
	}
}
