package register_dev

// deviceProfile 对齐 register_dev.rs:33-107 的 DeviceProfile（请求侧 wire）。
// 字段顺序即序列化顺序：上游在加密前保留该 JSON 字段顺序，顺序变化会改变
// ciphertext 与签名，故不得重排（见 TestDeviceProfileMatchesUpstreamGolden）。
// 数值字段用定宽无符号，避免 32 位平台溢出。
type deviceProfile struct {
	AvailableRAMSize   uint64 `json:"availableRamSize"`
	AvailableROMSize   uint64 `json:"availableRomSize"`
	AvailableSdSize    uint64 `json:"availableSDSize"`
	BasebandVer        string `json:"basebandVer"`
	BatteryLevel       uint32 `json:"batteryLevel"`
	BatteryStatus      uint32 `json:"batteryStatus"`
	Brand              string `json:"brand"`
	BuildSerial        string `json:"buildSerial"`
	Device             string `json:"device"`
	Imei               string `json:"imei"`
	Imsi               string `json:"imsi"`
	Manufacturer       string `json:"manufacturer"`
	UUID               string `json:"uuid"`
	Accelerometer      bool   `json:"accelerometer"`
	AccelerometerValue string `json:"accelerometerValue"`
	Gravity            bool   `json:"gravity"`
	GravityValue       string `json:"gravityValue"`
	Gyroscope          bool   `json:"gyroscope"`
	GyroscopeValue     string `json:"gyroscopeValue"`
	Light              bool   `json:"light"`
	LightValue         string `json:"lightValue"`
	Magnetic           bool   `json:"magnetic"`
	MagneticValue      string `json:"magneticValue"`
	Orientation        bool   `json:"orientation"`
	OrientationValue   string `json:"orientationValue"`
	Pressure           bool   `json:"pressure"`
	PressureValue      string `json:"pressureValue"`
	StepCounter        bool   `json:"step_counter"`
	StepCounterValue   string `json:"step_counterValue"`
	Temperature        bool   `json:"temperature"`
	TemperatureValue   string `json:"temperatureValue"`
}

// newDeviceProfile 对齐 register_dev.rs:108-139：固定设备画像，imei/uuid 都取 GUID。
// 不探测本机硬件——这是协议画像，不是真实硬件指纹。
func newDeviceProfile(guid string) deviceProfile {
	return deviceProfile{
		AvailableRAMSize: 4983533568,
		AvailableROMSize: 48114719,
		AvailableSdSize:  48114717,
		BatteryLevel:     100,
		BatteryStatus:    3,
		Brand:            "Redmi",
		BuildSerial:      "unknown",
		Device:           "marble",
		Imei:             guid,
		Manufacturer:     "Xiaomi",
		UUID:             guid,
	}
}

// wireDevice 对齐 register_dev.rs:28-32：只读 dfid，其余字段忽略。
type wireDevice struct {
	DFID string `json:"dfid"`
}
