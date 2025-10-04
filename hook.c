// https://developer.apple.com/library/archive/qa/qa1340/_index.html

#include <ctype.h>
#include <stdio.h>
#include <stdlib.h>

#include <mach/mach_init.h>
#include <mach/mach_interface.h>
#include <mach/mach_port.h>

#include <IOKit/IOMessage.h>
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <IOKit/ps/IOPowerSources.h>

#include "hook.h"
#include "pw-manager.h"

io_connect_t root_port; // a reference to the Root Power Domain IOService
long gMessageArgument;

int AllowPowerChange()
{
    return IOAllowPowerChange(root_port, gMessageArgument);
}

int CancelPowerChange()
{
    return IOCancelPowerChange(root_port, gMessageArgument);
}

void sleepCallBack(void* refCon, io_service_t service, natural_t messageType, void* messageArgument)
{
    gMessageArgument = (long)messageArgument;

    switch (messageType) {
    case kIOMessageCanSystemSleep:
        /* Idle sleep is about to kick in. This message will not be sent for forced sleep.
            Applications have a chance to prevent sleep by calling IOCancelPowerChange.
            Most applications should not prevent idle sleep.

            Power Management waits up to 30 seconds for you to either allow or deny idle
            sleep. If you don't acknowledge this power change by calling either
            IOAllowPowerChange or IOCancelPowerChange, the system will wait 30
            seconds then go to sleep.
        */

        // Cancel idle sleep
        // IOCancelPowerChange( root_port, (long)messageArgument );
        //  Allow idle sleep
        // IOAllowPowerChange(root_port, (long)messageArgument);

        canSystemSleepCallback();

        break;

    case kIOMessageSystemWillSleep:
        /* The system WILL go to sleep. If you do not call IOAllowPowerChange or
            IOCancelPowerChange to acknowledge this message, sleep will be
            delayed by 30 seconds.

            NOTE: If you call IOCancelPowerChange to deny sleep it returns
            kIOReturnSuccess, however the system WILL still go to sleep.
        */

        systemWillSleepCallback();

        break;

    case kIOMessageSystemWillPowerOn:
        // System has started the wake up process...

        systemWillPowerOnCallback();

        break;

    case kIOMessageSystemHasPoweredOn:
        // System has finished waking up...

        systemHasPoweredOnCallback();

        break;

    default:
        break;
    }
}


static void onLidMessage(void *refcon, io_service_t service, uint32_t messageType, void *messageArgument) {
//    if (messageType == kIOPMMessageClamshellStateChange) {
    //    printf("lid msg %08x with arg %08x\n", messageType, (uint32_t)messageArgument);
        //const int isClamshellClosed = ((int) messageArgument & kClamshellStateBit);
    //}

    pmNotificationCallback(0, messageType, messageArgument);
}

static void onPSNotification(void* context) {
    //printf("ps notification\n");
    pmNotificationCallback(1, 0, 0);
}


static io_object_t notification;
bool prepareIO() {
    IONotificationPortRef notifyPort = IONotificationPortCreate(kIOMainPortDefault); //kIOMasterPortDefault);
    CFRunLoopAddSource(
            CFRunLoopGetCurrent(),
            IONotificationPortGetRunLoopSource(notifyPort),
            kCFRunLoopCommonModes);
    io_service_t pmRootDomain = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("IOPMrootDomain"));
    if (!pmRootDomain) return false;
    kern_return_t kr = IOServiceAddInterestNotification(
            notifyPort, pmRootDomain, kIOGeneralInterest, onLidMessage, NULL, &notification
            );
    IOObjectRelease(pmRootDomain);

    CFRunLoopAddSource(CFRunLoopGetCurrent(),
            IOPSCreateLimitedPowerNotification(onPSNotification, NULL),
            //IOPSNotificationCreateRunLoopSource(onPSNotification, NULL),
            kCFRunLoopCommonModes);

    return kr == KERN_SUCCESS;
}

// notification port allocated by IORegisterForSystemPower
static IONotificationPortRef notifyPortRef;
// notifier object, used to deregister later
static io_object_t notifierObject;
int ListenNotifications()
{
    // this parameter is passed to the callback
    void* refCon;

    // register to receive system sleep notifications
    root_port = IORegisterForSystemPower(refCon, &notifyPortRef, sleepCallBack, &notifierObject);
    if (root_port == 0) {
        printf("IORegisterForSystemPower failed\n");
        return 1;
    }

    if (!prepareIO()) {
        printf("prepareIO() fail\n");
    }

    // add the notification port to the application runloop
    CFRunLoopAddSource(CFRunLoopGetCurrent(),
        IONotificationPortGetRunLoopSource(notifyPortRef), kCFRunLoopCommonModes);

    // Start the run loop to receive sleep notifications.
    CFRunLoopRun();

    // Not reached, CFRunLoopRun doesn't return in this case.
    return 0;
}

int StopListeningNotifications()
{
    if (notifyPortRef) {
        // remove the sleep notification port from the application runloop
        CFRunLoopRemoveSource(CFRunLoopGetCurrent(),
           IONotificationPortGetRunLoopSource(notifyPortRef),
           kCFRunLoopCommonModes);

        // deregister for system sleep notifications
        IODeregisterForSystemPower(&notifierObject);
    }

    if (root_port) {
        // IORegisterForSystemPower implicitly opens the Root Power Domain IOService
        // so we close it here
        IOServiceClose(root_port);
        root_port = 0;
    }

    if (notifyPortRef) {
        // destroy the notification port allocated by IORegisterForSystemPower
        IONotificationPortDestroy(notifyPortRef);
        notifyPortRef = NULL;
    }

    return 0;
}
