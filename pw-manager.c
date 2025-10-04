#include <ctype.h>
#include <stdio.h>
#include <stdlib.h>

#include <mach/mach_init.h>
#include <mach/mach_interface.h>
#include <mach/mach_port.h>

#include <IOKit/IOMessage.h>
#include <IOKit/pwr_mgt/IOPMLib.h>

#include "pw-manager.h"

static io_connect_t root_domain = IO_OBJECT_NULL;

bool openRootDomain() {
    if (root_domain == IO_OBJECT_NULL) {
        io_connect_t connection = IO_OBJECT_NULL;
        io_service_t pmRootDomain = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("IOPMrootDomain"));
        IOServiceOpen(pmRootDomain, current_task(), 0, &connection);
        if (connection == IO_OBJECT_NULL) {
            return false;
        }
        root_domain = connection;
    }
    return true;
}

void closeRootDomain() {
    io_connect_t h = root_domain;
    root_domain = IO_OBJECT_NULL;
    if (h != IO_OBJECT_NULL) {
        IOServiceClose(h);
    }
}

// ClamShellSleep code from https://github.com/x74353/CDMManager-Sample
// thanks to William Gustafson (https://github.com/x74353)
bool pmDisableClamShellSleep(bool disable)
{
    openRootDomain();

    uint32_t num_outputs = 0;
    uint32_t input_count = 1;
    uint64_t input[input_count];
    input[0] = (uint64_t) { disable ? 1 : 0 };
    return IOConnectCallScalarMethod(root_domain, kPMSetClamshellSleepState, input, input_count, NULL, &num_outputs) == KERN_SUCCESS;
}

bool pmSetDisplayPowerOn(bool on) {
    openRootDomain();

    uint32_t num_outputs = 0;
    uint32_t input_count = 1;
    uint64_t input[input_count];
    input[0] = (uint64_t) { on ? 1 : 0 };
    return IOConnectCallScalarMethod(root_domain, kPMSetDisplayPowerOn, input, input_count, NULL, &num_outputs) == KERN_SUCCESS;
}

bool pmSleepSystem() {
    openRootDomain();

    uint32_t num_outputs = 1;
    uint64_t retv;
    if (IOConnectCallScalarMethod(root_domain, kPMSleepSystem, NULL, 0, &retv, &num_outputs) != KERN_SUCCESS) {
        return false;
    }
    return retv == KERN_SUCCESS;
}
