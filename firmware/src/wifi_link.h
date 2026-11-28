#pragma once

#include <IPAddress.h>

// Wi-Fi station connection, live link stats and the cloud ping probe.
void wifiConnect();
bool wifiConnected();
long wifiRssi();
IPAddress wifiLocalIp();

// Latest cloud round-trip in ms; -1 = unknown/unreachable
long wifiPingMs();

// Probe DNS + TCP handshake to the cloud; blocks up to 1.5 s
void wifiProbePing();
