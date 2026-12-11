#include <Arduino.h>

#include "config.h"
#include "leds.h"
#include "readings.h"
#include "uplink.h"

#if LEDS_ENABLED

namespace {

// Slow blink: the socket is coming back. Fast blink: the link is fine but
// there is nothing to send yet.
constexpr unsigned BLINK_MS = 500;
constexpr unsigned FAST_MS  = 150;

constexpr int LED_COUNT = 4;
enum { RED, ORANGE, YELLOW, GREEN, NONE = -1 };

constexpr int PINS[LED_COUNT] = {
    LED_RED_PIN, LED_ORANGE_PIN, LED_YELLOW_PIN, LED_GREEN_PIN,
};

unsigned long lastToggle = 0;
bool blinkOn = true;

// Rung currently shown, so a change of state restarts the blink phase.
int lastLit = NONE;
bool lastBlink = false;
unsigned lastPeriod = 0;

// Last pattern written, so the GPIOs are only touched on a change.
int shownLit = NONE;
bool shownOn = false;

void drive(int index, bool on) {
    if (!LED_ACTIVE_HIGH) on = !on;
    digitalWrite(PINS[index], on ? HIGH : LOW);
}

// Light one lamp (or none, for the off phase of a blink).
void show(int lit, bool on) {
    if (lit == shownLit && on == shownOn) return;
    shownLit = lit;
    shownOn = on;
    for (int i = 0; i < LED_COUNT; i++) drive(i, on && i == lit);
}

}  // namespace

void ledsInit() {
    for (int i = 0; i < LED_COUNT; i++) {
        pinMode(PINS[i], OUTPUT);
        drive(i, false);
    }
    shownLit = NONE;
    shownOn = false;
}

void ledsUpdate() {
    // The ladder: first failing rung wins.
    int lit;
    bool blink = false;
    unsigned period = BLINK_MS;

    if (!uplinkWifiUp()) {
        lit = RED;
    } else if (!uplinkCloudConnected()) {
        lit = ORANGE;
        blink = true;
    } else if (!uplinkCloudAuthed()) {
        lit = YELLOW;
    } else if (uplinkSensorsEnabled() && !readingsAllReal()) {
        lit = YELLOW;
        blink = true;
        period = FAST_MS;
    } else {
        lit = GREEN;
    }

    unsigned long now = millis();

    // Entering a rung restarts the phase, so a blink always starts lit and
    // the previous rung's timer cannot leak into this one.
    if (lit != lastLit || blink != lastBlink || period != lastPeriod) {
        lastLit = lit;
        lastBlink = blink;
        lastPeriod = period;
        blinkOn = true;
        lastToggle = now;
    }

    if (!blink) {
        show(lit, true);
        return;
    }

    if (now - lastToggle >= period) {
        lastToggle = now;
        blinkOn = !blinkOn;
    }
    show(lit, blinkOn);
}

#else

void ledsInit() {}
void ledsUpdate() {}

#endif
