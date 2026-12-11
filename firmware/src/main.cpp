#include <Arduino.h>

#include "uplink.h"
#include "config.h"
#include "config_generated.h"
#include "screens.h"
#include "readings.h"
#include "leds.h"
#include "ui.h"

static void fillConfig(DeviceConfig &cfg) {
    snprintf(cfg.deviceId, sizeof(cfg.deviceId), "%s", CONFIG_DEVICE_ID);
    snprintf(cfg.name, sizeof(cfg.name), "%s", CONFIG_NAME);
    snprintf(cfg.location, sizeof(cfg.location), "%s", CONFIG_LOCATION);
    snprintf(cfg.ssid, sizeof(cfg.ssid), "%s", CONFIG_WIFI_SSID);
    snprintf(cfg.password, sizeof(cfg.password), "%s", CONFIG_WIFI_PASS);
    snprintf(cfg.wsHost, sizeof(cfg.wsHost), "%s", CONFIG_WS_HOST);
    cfg.wsPort = CONFIG_WS_PORT;
    snprintf(cfg.wsPath, sizeof(cfg.wsPath), "%s", CONFIG_WS_PATH);
    cfg.wsTls = CONFIG_WS_TLS;
    memcpy(cfg.seed, CONFIG_SEED, 32);
    cfg.sensorsEnabled = CONFIG_SENSORS_ENABLED;
    cfg.sensorsIntervalSec = CONFIG_SENSORS_INTERVAL_SEC;
    cfg.internalEnabled = CONFIG_INTERNAL_ENABLED;
    cfg.internalIntervalSec = CONFIG_INTERNAL_INTERVAL_SEC;
}

unsigned long lastUpdate = 0;
bool wasConnected = false;
DeviceConfig cfg;

void setup() {
    Serial.begin(115200);

    displayInit();
    ledsInit();
    readingsBegin();  // AHT20 + BMP280 on the same I2C bus as the display

    fillConfig(cfg);
    Serial.printf("config: device=%s ws=%s:%u%s\n",
                  cfg.deviceId, cfg.wsHost, cfg.wsPort, cfg.wsPath);
    uplinkBegin(cfg);

    screensReset();  // start the rotation on screen 0
    sensorsUpdate();
    screensDraw();   // put the first screen up straight away
}

void loop() {
    uplinkLoop();

    // Every pass, not just on the display tick: this times its own blink.
    ledsUpdate();

    // The NETWORK page animates while Wi-Fi is down; everything else is
    // redrawn on the slow tick.
    unsigned long interval =
        screensNeedsFastRefresh() ? CONNECTING_UPDATE_MS : DISPLAY_UPDATE_MS;
    if (millis() - lastUpdate < interval) return;
    lastUpdate = millis();

    if (uplinkWifiUp()) {
        if (!wasConnected) {
            Serial.printf("wifi: connected ip=%s\n", uplinkLocalIp().toString().c_str());
            wasConnected = true;
        }
    } else {
        wasConnected = false;
    }

    // The rotation runs whether or not there is a link: SENSORS and DEVICE
    // only need local data, and NETWORK shows the connecting state itself.
    screensAdvanceIfDue();
    sensorsUpdate();
    screensDraw();
}
