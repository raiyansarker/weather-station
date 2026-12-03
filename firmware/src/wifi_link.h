#pragma once

#include <IPAddress.h>

// Wi-Fi station connection, live link stats and the cloud ping probe.
// The probe runs on its own background task, so a slow or unreachable
// cloud can never stall the caller.
void wifiConnect();
bool wifiConnected();
long wifiRssi();
IPAddress wifiLocalIp();

// Latest cloud round-trip in ms; -1 = unknown/unreachable
long wifiPingMs();
