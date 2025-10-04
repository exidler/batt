package main

import (
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

var (
	maintainedChargingInProgress = false
	maintainLoopLock             = &sync.Mutex{}
	// wg is used to skip several loops when system woke up or before sleep
	wg           = &sync.WaitGroup{}
	loopInterval = time.Duration(60) * time.Second
	wantCharge   = false
)

func infiniteLoop() {
	for {
		maintainLoop()
		time.Sleep(loopInterval)
	}
}

func maintainLoop() bool {
	tsBeforeWait := time.Now()
	wg.Wait()
	tsAfterWait := time.Now()
	if tsAfterWait.Sub(tsBeforeWait) > time.Second*1 {
		logrus.Debugf("this maintain loop waited %d seconds after being initiated, now ready to execute", int(tsAfterWait.Sub(tsBeforeWait).Seconds()))
	}

	return maintainLoopInner()
}

func maintainLoopForced() bool {
	return maintainLoopInner()
}

func maintainLoopInner() bool {
	maintainLoopLock.Lock()
	defer maintainLoopLock.Unlock()

	upper := config.Limit
	delta := config.LowerLimitDelta
	lower := upper - delta
	maintain := upper < 100

	isChargingEnabled, err := smcConn.IsChargingEnabled()
	if err != nil {
		logrus.Errorf("IsChargingEnabled failed: %v", err)
		return false
	}

	// If maintain is disabled, we don't care about the battery charge, enable charging anyway.
	if !maintain {
		logrus.Debug("limit set to 100%, maintain loop disabled")
		if !isChargingEnabled {
			logrus.Debug("charging disabled, enabling")
			err = smcConn.EnableCharging()
			if err != nil {
				logrus.Errorf("EnableCharging failed: %v", err)
				return false
			}
			if batteryCharge, err := smcConn.GetBatteryCharge(); err == nil {
				smcConn.SetMagsafeCharging(batteryCharge < 100)
			}
		}
		maintainedChargingInProgress = false
		return true
	}

	batteryCharge, err := smcConn.GetBatteryCharge()
	if err != nil {
		logrus.Errorf("GetBatteryCharge failed: %v", err)
		return false
	}

	isPluggedIn, err := smcConn.IsPluggedIn()
	if err != nil {
		logrus.Errorf("IsPluggedIn failed: %v", err)
		return false
	}

	if isChargingEnabled && isPluggedIn {
		maintainedChargingInProgress = true
	} else {
		maintainedChargingInProgress = false
	}

	printStatus(batteryCharge, lower, upper, isChargingEnabled, isPluggedIn, maintainedChargingInProgress)

	if batteryCharge < lower || isChargingEnabled {
		wantCharge = true
	}

	if wantCharge && !isChargingEnabled {
		logrus.Infof("battery charge %d%%. Limits %d%% (%d-%d), wantCharge=%v. Charging is disabled, enabling charging",
			batteryCharge,
			lower,
			upper,
			delta,
			wantCharge,
		)
		err = smcConn.EnableCharging()
		if err != nil {
			logrus.Errorf("EnableCharging failed: %v", err)
			return false
		}
		isChargingEnabled = true
		maintainedChargingInProgress = true
	}

	if batteryCharge >= upper && isChargingEnabled {
		logrus.Infof("battery charge %d%% reached %d%% but charging is enabled, disabling charging",
			batteryCharge,
			upper,
		)
		err = smcConn.DisableCharging()
		if err != nil {
			logrus.Errorf("DisableCharging failed: %v", err)
			return false
		}
		isChargingEnabled = false
		wantCharge = false
		maintainedChargingInProgress = false
	}

	updateMagsafeLed(isChargingEnabled)
	// batteryCharge >= upper - delta && batteryCharge < upper
	// do nothing, keep as-is

	return true
}

func updateMagsafeLed(isChargingEnabled bool) {
	ledCharging, err := smcConn.IsMagsafeCharging()
	if err != nil {
		logrus.Errorf("IsMagsafeCharging failed: %v", err)
	}

	req := 0
	if isChargingEnabled {
		req = 1
	}
	if req != ledCharging {
		smcConn.SetMagsafeCharging(isChargingEnabled)
	}
}

func printStatus(batteryCharge int, lower int, upper int, isChargingEnabled bool, isPluggedIn bool, maintainedChargingInProgress bool) {
	logrus.Debugf("batt=%d, threshold=%d..%d, chargeEnabled=%t:%t, ac=%t, maintCharging=%t",
		batteryCharge,
		lower,
		upper,
		isChargingEnabled,
		wantCharge,
		isPluggedIn,
		maintainedChargingInProgress,
	)
}
