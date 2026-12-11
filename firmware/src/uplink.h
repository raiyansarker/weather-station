#pragma once

#include <Arduino.h>
#include <stdint.h>

struct DeviceConfig {
    char deviceId[48];
    char name[64];
    char location[64];

    char ssid[33];
    char password[64];

    char wsHost[96];
    uint16_t wsPort;
    char wsPath[64];
    bool wsTls;

    uint8_t seed[32];

    bool sensorsEnabled;
    unsigned sensorsIntervalSec;
    bool internalEnabled;
    unsigned internalIntervalSec;
};

void uplinkBegin(const DeviceConfig &cfg);
void uplinkLoop();
bool uplinkWifiUp();
bool uplinkCloudConnected();  // websocket open, maybe not authenticated yet
bool uplinkCloudAuthed();
bool uplinkSensorsEnabled();  // are telemetry frames enabled at all in config
long uplinkPingMs();  // last server-measured RTT, -1 until a fresh sample
long uplinkRssi();
IPAddress uplinkLocalIp();
