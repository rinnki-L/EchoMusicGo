package register_dev

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

// newEnvelope 是测试缝：让用例用固定 seed 构造可解密的响应。
// 生产路径始终是 apiutil.NewRegistrationEnvelope（真随机 seed）。

type mockClient struct {
	called bool
	gotID  apiutil.Identity
	gotEP  apiutil.Endpoint
	raw    []byte
	err    error
}

func (m *mockClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.called = true
	m.gotID = id
	m.gotEP = ep
	return m.raw, m.err
}

func TestExecuteRequiresGUID(t *testing.T) {
	m := &mockClient{}
	_, err := Execute(context.Background(), m, apiutil.Identity{MID: "mid", DFID: "-"})
	if err == nil {
		t.Fatal("空 GUID 应报错")
	}
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindInput {
		t.Fatalf("期望 input 错误，得到 %v", err)
	}
	if m.called {
		t.Fatal("校验失败时不应发请求")
	}
}

func TestExecuteEndpointShapeAndDecrypt(t *testing.T) {
	const seed = "iiiiii"
	old := newEnvelope
	newEnvelope = func(value any) (*apiutil.PlaylistEnvelope, error) {
		return apiutil.PlaylistEnvelopeWithSeed(value, 0, "", seed)
	}
	t.Cleanup(func() { newEnvelope = old })

	// 用同一 seed 加密响应，验证 Execute 的解密 → Convert 通路。
	reply := []byte(`{"status":1,"error_code":0,"data":{"dfid":"device-42"}}`)
	replyEnvelope, err := apiutil.PlaylistEnvelopeWithSeed(json.RawMessage(reply), 0, "", seed)
	if err != nil {
		t.Fatal(err)
	}
	m := &mockClient{raw: replyEnvelope.Body}
	id := apiutil.Identity{
		UserID: 5, Token: "SECRET", T1: "T1-SECRET",
		GUID: "0123456789abcdef0123456789abcdef", MID: "mid", DFID: "-",
	}
	device, err := Execute(context.Background(), m, id)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if device.DFID != "device-42" {
		t.Fatalf("dfid=%q", device.DFID)
	}
	if !m.called {
		t.Fatal("client not called")
	}
	// 注册必须是匿名快照：账号字段全部清零。
	if m.gotID.UserID != 0 || m.gotID.Token != "" || m.gotID.T1 != "" {
		t.Fatalf("注册身份未匿名化: %+v", struct{ U, T uint64 }{})
	}

	ep := m.gotEP
	if ep.Origin != apiutil.OriginRegistration ||
		ep.Path != "/risk/v3/r_register_dev" ||
		ep.Method != http.MethodPost {
		t.Fatalf("endpoint mismatch: %+v", ep)
	}
	for key, want := range map[string]string{"part": "1", "platid": "1"} {
		if ep.Params[key] != want {
			t.Errorf("params[%s]=%q，期望 %q", key, ep.Params[key], want)
		}
	}
	if len(ep.Params["p"]) != 256 { // 1024-bit RSA 密文的 hex
		t.Errorf("portrait 长度异常: %d", len(ep.Params["p"]))
	}
	if _, err := base64.StdEncoding.DecodeString(string(ep.Body)); err != nil {
		t.Errorf("body 不是 base64: %v", err)
	}
	for _, header := range []string{"Content-Type", "Accept", "kg-rc", "kg-thash", "kg-rec", "kg-rf"} {
		if ep.Headers[header] == "" {
			t.Errorf("缺少 header %s", header)
		}
	}
	if ep.Headers["Content-Type"] != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type=%q", ep.Headers["Content-Type"])
	}
	if strings.Contains(string(ep.Body), "SECRET") {
		t.Error("body 泄露了账号凭证")
	}
}

// TestDeviceProfileMatchesUpstreamGolden 对照上游固定向量
// tests/fixtures/protocol/register-dev-request-20261017.json（470c938）：
// 同一 GUID + seed 必须得到逐字节相同的 plaintext 与 ciphertext。
// plaintext 顺序错、画像字段值错，此测试都会红。
func TestDeviceProfileMatchesUpstreamGolden(t *testing.T) {
	profile := newDeviceProfile("0123456789abcdef0123456789abcdef")
	plain, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != goldenPlain {
		t.Fatalf("plaintext 与上游向量不一致\n got: %s\nwant: %s", plain, goldenPlain)
	}
	envelope, err := apiutil.PlaylistEnvelopeWithSeed(profile, 0, "", "iiiiii")
	if err != nil {
		t.Fatal(err)
	}
	if string(envelope.Base64Body()) != goldenCipher {
		t.Fatalf("ciphertext 与上游向量不一致")
	}
	decrypted, err := envelope.Decrypt(envelope.Body)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if string(decrypted) != goldenPlain {
		t.Fatal("解密结果与 plaintext 不一致")
	}
}

const goldenPlain = `{"availableRamSize":4983533568,"availableRomSize":48114719,"availableSDSize":48114717,"basebandVer":"","batteryLevel":100,"batteryStatus":3,"brand":"Redmi","buildSerial":"unknown","device":"marble","imei":"0123456789abcdef0123456789abcdef","imsi":"","manufacturer":"Xiaomi","uuid":"0123456789abcdef0123456789abcdef","accelerometer":false,"accelerometerValue":"","gravity":false,"gravityValue":"","gyroscope":false,"gyroscopeValue":"","light":false,"lightValue":"","magnetic":false,"magneticValue":"","orientation":false,"orientationValue":"","pressure":false,"pressureValue":"","step_counter":false,"step_counterValue":"","temperature":false,"temperatureValue":""}`

const goldenCipher = `iOQgM1XYo2lERx8HYfW6Xe/ZktrQEmO9ZGZBLffWxNPc9KywYoiIvPgMJ9R2b3PQ5w5i75r8cPaVOxUvZp52vYbTpIL3aD8BJQvuZmvR/nyjBhvTggowyNfYb7x6+VbpGUdyc9/0dV6LybI5NgLxX3/GcAJhaI7uw8BQoTmX+85vREHN4paFD7/8MAKMxElwmn+RY7BltFbqN3EFnlu+oOuqhpU7we57sfGxhX3kK9NKA5i8BvaQxn8ucJXD/fDFJVo9zHh7iNPG5jBsf/4oNnMzvquWCcEX7DHK2ha0F7J90vfF3w2CD/BZtxjuYfVAepxofoPuQpu6+ctT0OuEAOCZ4WSCjl+x8veeRx5whtU/HwOi99k+tmlrGi147u62vjRZbuwLfm0yzb0jdhtLTAR82b2FnNfpEmqAVPgcSeUXDNV5zjBSBbn5ejMbAqsHdEkK2hvIBVmClm/eG8hgSJ0Ryr/ywUALvxH8cMCZiiMsg4Dc+8AqDZR6o4SAXSxWIf+VS8clxlLqHAfvxgPmuOLm49N0GoVbGPOL+62Ahb+DEY0+asVufHGmAREl6mThpfxHBvxw0giAIrC2qEnAwK4rVA2hE6DbhTKLFirbu77gf70eA8mXWjrL3v/20qGimaKkZYk/uGfYHty3mDU2OHR6MtOYZ8Z9pMy8EOBaKjP0h5ereQwQmSVf221yTtfXt+w2bvbaQHGABYHTprqP/Zdf0xrIrcQXkiEgJVy6AEVjKUPMRKZ8ZyTFDVLqJDqHZkyPtCoMlRi24OqeGtxQUuBvI9vKaVFiLrIpbyUjOPjuFkTlvLtRm0HR005j43/qIhfgMH4b5br+emxA26GazAUIocfpe2cjhXK2TnzE7BNvU6iujiA107664DTFGrr/`
