package main

/*
#cgo LDFLAGS: -framework IOKit
#include "pw-manager.h"
*/
import "C"

import (
	"fmt"
	"os/exec"
	"time"
	"unsafe"

	"github.com/sirupsen/logrus"
)

const (
	pmLoopDefaultSleep = 1_500 * time.Millisecond
	lidSleepBattery    = 2 * time.Second
	lidSleepAc         = 2 * time.Second
)

var (
	// iokit_common_msg(0x280)
	// /Library/Developer/CommandLineTools/SDKs/MacOSX12.3.sdk/System/Library/Frameworks/IOKit.framework/Versions/A/Headers/IOMessage.h
	//
	kMessages = map[uint32]string{
		0xe0000280: "kIOMessageSystemWillSleep",
		0xe0000300: "_kIOMessageSystemHasPoweredOn",
		0xe0000320: "kIOMessageSystemWillPowerOn",
		0xe0034100: "msgLidClosed",
		0xe0034110: "_kIOPMMessageFeatureChange",
		0xe0034120: "_kIOPMMessageInternalBatteryFullyDischarged",
		0xe0034130: "_kIOPMMessageSystemPowerEventOccurred",
		0xe0034140: "_kIOPMMessageSleepWakeUUIDChange",
		0xe0034150: "_kIOPMMessageDriverAssertionsChanged",
	}

	lidClosed          = false
	lidClosedTime      = time.Now()
	acPowered          = false
	chargingNow        = false
	batteryPercent     = 0
	pmInDeepSleep      = false
	pmSetSleepDisabled = false
)

func isWantCharge() bool {
	return wantCharge
}

func disableSleep(disable bool) {
	//if true {
	//	return
	//}
	if pmSetSleepDisabled == disable {
		return
	}
	pmSetSleepDisabled = disable

	v := "0"
	if disable {
		v = "1"
	}
	logrus.Debugf("pmset disable sleep %v", v)
	cmd := exec.Command("pmset", "-c", "disablesleep", v)
	err := cmd.Run()
	if err != nil {
		logrus.Errorf("error running pmset %v", err)
	}
	time.Sleep(250 * time.Millisecond)
}

//export pmNotificationCallback
func pmNotificationCallback(t1 C.int, msg C.int, msgArg unsafe.Pointer) {
	msgText, found := kMessages[uint32(msg)]
	if !found {
		msgText = fmt.Sprintf("%08x", uint32(msg))
	}
	if t1 == 1 {
		msgText = "intPowerSourceChanged"
	}
	if msgText[0] == '_' {
		return
	}

	invalidatePowerStates()
	logrus.Debugf("pmCb: %s 0x%08x, wantCharge=%v, ac=%v, batt=%d, charging=%v",
		msgText, uintptr(msgArg), wantCharge, acPowered, batteryPercent, chargingNow)
	if t1 == 1 {
		maintainLoopForced()
		blockSleep := acPowered && isWantCharge()
		disableSleep(blockSleep)
		pmDisableLidSleep(blockSleep)
		if blockSleep {
			go func() {
				time.Sleep(500 * time.Millisecond)
				for i := 0; i < 4; i++ {
					pmDisableLidSleep(true)
					time.Sleep(500 * time.Millisecond)
				}
			}()
			go func() {
				time.Sleep(10 * time.Second)
				pmDisableLidSleep(true)
				disableSleep(false)
			}()
		}
	}
}

func powerManagerInfiniteLoop() {
	if !C.openRootDomain() {
		logrus.Errorf("fail to open pm root domain")
		return
	}
	if true {
		return
	}

	pmDisableLidSleep(true)
	for {
		powerManagerLoopInner()
		time.Sleep(pmLoopDefaultSleep)
	}
}

func invalidatePowerStates() {
	lid, err := smcConn.IsLidClosed()
	if err != nil {
		logrus.Errorf("fail to get lid state %v", err)
		return
	}

	now := time.Now()
	if lid != lidClosed {
		logrus.Debugf("lid closed: %v", lid)
		lidClosed = lid
		if lid {
			lidClosedTime = now
		}
	}

	ac, err := smcConn.IsPluggedIn()
	if err != nil {
		logrus.Errorf("fail to get ac state")
		return
	}
	if ac != acPowered {
		logrus.Debugf("ac powered changed: %v", ac)
		acPowered = ac
	}

	batt, err := smcConn.GetBatteryCharge()
	if err != nil {
		logrus.Errorf("fail to get battery percent")
		return
	}
	if batt != batteryPercent {
		logrus.Debugf("battery percent: %v", batt)
		batteryPercent = batt
	}

	if ac {
		chargingEnabled, err := smcConn.IsChargingEnabled()
		if err != nil {
			logrus.Errorf("fail to get charging enabled %v", err)
		}
		chargingNow = chargingEnabled
	} else {
		chargingNow = false
	}
}

func powerManagerLoopInner() {
	logrus.Tracef("powerManagerLoopInner")

	now := time.Now()
	acPoweredLast := acPowered
	invalidatePowerStates()

	if lidClosed {
		pmSetDisplayPowerOn(true)
	}

	if !lidClosed || acPoweredLast != acPowered || isWantCharge() && acPowered {
		//disableSleep(true)
		return
	}

	dur := lidSleepBattery
	if acPowered {
		dur = lidSleepAc
	}
	elapsed := now.Sub(lidClosedTime)

	if elapsed > dur {
		if pmInDeepSleep {
			logrus.Debugf("must be in sleep, but alive and want to sleep")
		} else {
			logrus.Debugf("ask to sleep, ac=%v, beforeSleep=%v", acPowered, dur)
			//disableSleep(false)
			pmSleepNow()
		}
	}
}

func pmDisableLidSleep(disable bool) {
	logrus.Tracef("pmDisableLidSleep(%v) called", disable)
	ret := bool(C.pmDisableClamShellSleep(C.bool(disable)))
	if !ret {
		logrus.Errorf("pmDisableLidSleep(%v) failed", disable)
	}
}

func pmSetDisplayPowerOn(on bool) {
	logrus.Tracef("pmSetDisplayPowerOn(%v) called", on)
	ret := bool(C.pmSetDisplayPowerOn(C.bool(on)))
	if !ret {
		logrus.Errorf("pmSetDisplayPowerOn(%v) failed", on)
	}
}

func pmSleepNow() bool {
	logrus.Tracef("pmSleepNow() called")
	ret := C.pmSleepSystem()
	if !ret {
		logrus.Errorf("pmSleepNow() failed")
	}
	return bool(ret)
}

func releasePowerManager() {
	pmDisableLidSleep(false)
	disableSleep(false)
	C.closeRootDomain()
}
