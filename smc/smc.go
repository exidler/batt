package smc

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/charlie0129/gosmc"
	"github.com/sirupsen/logrus"
)

// Connection is a wrapper of gosmc.Connection.
type AppleSMC struct {
	conn *gosmc.Connection

	// capabilities is a map of SMC keys and their availability. Cached
	// after Open() call to avoid unnecessary SMC reads.
	capabilities map[string]bool
}

type MagsafeLedState int

const (
	LedOff    MagsafeLedState = 1
	LedGreen  MagsafeLedState = 3
	LedOrange MagsafeLedState = 4
	// LedErrorOnce - does not work on china clones
	LedErrorOnce MagsafeLedState = 5
	// LedErrorPerm - does not work on china clones
	LedErrorPerm MagsafeLedState = 6
)

// New returns a new Connection.
func New() *AppleSMC {
	return &AppleSMC{
		conn:         gosmc.New(),
		capabilities: make(map[string]bool),
	}
}

// Open opens the connection.
func (c *AppleSMC) Open() error {
	err := c.conn.Open()
	if err != nil {
		return err
	}

	for _, key := range allKeys {
		c.capabilities[key] = c.test(key)
	}

	return nil
}

// test tells whether the key exists in SMC.
func (c *AppleSMC) test(key string) bool {
	v, err := c.Read(key)
	return err == nil && len(v.Bytes) > 0
}

// Close closes the connection.
func (c *AppleSMC) Close() error {
	return c.conn.Close()
}

// Read reads a value from SMC.
func (c *AppleSMC) Read(key string) (gosmc.SMCVal, error) {
	logrus.Tracef("trying to read %s", key)

	v, err := c.conn.Read(key)
	if err != nil {
		return v, err
	}

	logrus.Tracef("read %s succeed, value=%#v", key, v)

	return v, nil
}

// Write writes a value to SMC.
func (c *AppleSMC) Write(key string, value []byte) error {
	logrus.Tracef("trying to write %#v to %s", value, key)

	err := c.conn.Write(key, value)
	if err != nil {
		return err
	}

	logrus.Tracef("write %#v to %s succeed", value, key)

	return nil
}

// IsChargingEnabled returns whether charging is enabled.
func (c *AppleSMC) IsChargingEnabled() (bool, error) {
	logrus.Tracef("IsChargingEnabled called")

	// Pre-Tahoe firmware versions.
	if c.capabilities[ChargingKey1] && c.capabilities[ChargingKey2] {
		v, err := c.Read(ChargingKey1) // Key1 is enough, we can skip key2.
		if err != nil {
			return false, err
		}

		ret := len(v.Bytes) == 1 && v.Bytes[0] == 0x0
		logrus.Tracef("IsChargingEnabled returned %t", ret)

		return ret, nil
	}

	// Tahoe firmware versions.
	v, err := c.Read(ChargingKey3)
	if err != nil {
		return false, err
	}

	ret := len(v.Bytes) == 4 && bytes.Equal(v.Bytes, []byte{0x00, 0x00, 0x00, 0x00})
	logrus.Tracef("IsChargingEnabled returned %t", ret)

	return ret, nil
}

// EnableCharging enables charging.
func (c *AppleSMC) EnableCharging() error {
	logrus.Tracef("EnableCharging called")

	// Pre-Tahoe firmware versions.
	if c.capabilities[ChargingKey1] && c.capabilities[ChargingKey2] {
		err := c.Write(ChargingKey1, []byte{0x0})
		if err != nil {
			return err
		}
		err = c.Write(ChargingKey2, []byte{0x0})
		if err != nil {
			return err
		}
	} else {
		// Tahoe firmware versions.
		err := c.Write(ChargingKey3, []byte{0x00, 0x00, 0x00, 0x00})
		if err != nil {
			return err
		}
	}

	return c.EnableAdapter()
}

// DisableCharging disables charging.
func (c *AppleSMC) DisableCharging() error {
	logrus.Tracef("DisableCharging called")

	// Pre-Tahoe firmware versions.
	if c.capabilities[ChargingKey1] && c.capabilities[ChargingKey2] {
		err := c.Write(ChargingKey1, []byte{0x2})
		if err != nil {
			return err
		}
		err = c.Write(ChargingKey2, []byte{0x2})
		if err != nil {
			return err
		}
		return nil
	}

	// Tahoe firmware versions.
	return c.Write(ChargingKey3, []byte{0x01, 0x00, 0x00, 0x00})
}

var (
	ErrNoAdapterCapability = errors.New("no adapter capability found")
)

// IsAdapterEnabled returns whether the adapter is plugged in.
func (c *AppleSMC) IsAdapterEnabled() (bool, error) {
	logrus.Tracef("IsAdapterEnabled called")

	var ret bool
	var key string

	switch {
	case c.capabilities[AdapterKey1]:
		key = AdapterKey1
	case c.capabilities[AdapterKey2]:
		key = AdapterKey2
	case c.capabilities[AdapterKey3]: // Tahoe firmware versions.
		key = AdapterKey3
	default:
		return false, ErrNoAdapterCapability
	}

	v, err := c.Read(key)
	if err != nil {
		return false, err
	}

	ret = len(v.Bytes) == 1 && v.Bytes[0] == 0x0

	logrus.Tracef("IsAdapterEnabled returned %t", ret)

	return ret, nil
}

// EnableAdapter enables the adapter.
func (c *AppleSMC) EnableAdapter() error {
	logrus.Tracef("EnableAdapter called")

	switch {
	case c.capabilities[AdapterKey1]:
		return c.Write(AdapterKey1, []byte{0x0})
	case c.capabilities[AdapterKey2]:
		return c.Write(AdapterKey2, []byte{0x0})
	case c.capabilities[AdapterKey3]: // Tahoe firmware versions.
		return c.Write(AdapterKey3, []byte{0x0})
	default:
		return ErrNoAdapterCapability
	}
}

// DisableAdapter disables the adapter.
func (c *AppleSMC) DisableAdapter() error {
	logrus.Tracef("DisableAdapter called")

	switch {
	case c.capabilities[AdapterKey1]:
		return c.Write(AdapterKey1, []byte{0x1})
	case c.capabilities[AdapterKey2]:
		return c.Write(AdapterKey2, []byte{0x1})
	case c.capabilities[AdapterKey3]: // Tahoe firmware versions.
		return c.Write(AdapterKey3, []byte{0x8})
	default:
		return ErrNoAdapterCapability
	}
}

// GetBatteryCharge returns the battery charge.
func (c *AppleSMC) GetBatteryCharge() (int, error) {
	logrus.Tracef("GetBatteryCharge called")

	// BUIC (arm64)
	// BBIF (intel)
	v, err := c.Read(BatteryChargeKey)
	if err != nil {
		return 0, err
	}

	if len(v.Bytes) != 1 {
		return 0, fmt.Errorf("incorrect data length %d!=1", len(v.Bytes))
	}

	return int(v.Bytes[0]), nil
}

// IsPluggedIn returns whether the device is plugged in.
func (c *AppleSMC) IsPluggedIn() (bool, error) {
	logrus.Tracef("IsPluggedIn called")

	v, err := c.Read(ACPowerKey)
	if err != nil {
		return false, err
	}

	ret := len(v.Bytes) == 1 && int8(v.Bytes[0]) > 0
	logrus.Tracef("IsPluggedIn returned %t", ret)

	return ret, nil
}

func (c *AppleSMC) SetMagsafeLedState(state MagsafeLedState) error {
	logrus.Tracef("SetMagsafeLedState(%v) called", state)

	return c.Write(MagSafeLedKey, []byte{byte(state)})
}

func (c *AppleSMC) GetMagsafeLedState() (MagsafeLedState, error) {
	logrus.Tracef("GetMagsafeLedState called")

	v, err := c.Read(MagSafeLedKey)
	if err != nil || len(v.Bytes) != 1 {
		return LedOrange, err
	}

	rawState := MagsafeLedState(v.Bytes[0])
	ret := LedOrange
	switch rawState {
	case LedOff, LedGreen, LedOrange, LedErrorOnce, LedErrorPerm:
		ret = rawState
	case 2:
		ret = LedGreen
	}
	logrus.Tracef("GetMagsafeLedState returned %v", ret)
	return ret, nil
}

func (c *AppleSMC) SetMagsafeCharging(charging bool) error {
	state := LedGreen
	if charging {
		state = LedOrange
	}
	return c.SetMagsafeLedState(state)
}

func (c *AppleSMC) SetMagsafeBlinking() error {
	return c.SetMagsafeLedState(LedErrorPerm)
}

func (c *AppleSMC) IsMagsafeCharging() (int, error) {
	state, err := c.GetMagsafeLedState()

	ret := -1
	if state == LedOrange {
		ret = 1
	} else if state == LedGreen {
		ret = 0
	}
	return ret, err
}

func (c *AppleSMC) IsLidClosed() (bool, error) {
	logrus.Tracef("IsLidClosed called")

	v, err := c.Read(LidClosedState)
	if err != nil {
		return false, err
	}

	ret := len(v.Bytes) == 1 && v.Bytes[0] != 0
	logrus.Tracef("IsLidClosed returned %t", ret)

	return ret, nil
}
