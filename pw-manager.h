#pragma once

#include <ctype.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>

extern void pmNotificationCallback(int t1, int msg, void* arg);

bool openRootDomain();
void closeRootDomain();
bool pmDisableClamShellSleep(bool disable);
bool pmSetDisplayPowerOn(bool on);
bool pmSleepSystem();
