#pragma once

// Status LEDs: four lamps showing how far the uplink has got, highest
// priority first. Exactly one lamp is lit at a time.
//
//   red    solid   no Wi-Fi
//   orange blink   Wi-Fi up, WebSocket down or reconnecting
//   yellow solid   socket open, not authenticated yet
//   yellow blink   authenticated, but no live sensor readings (telemetry
//                  frames are held back until the AHT20/BMP280 answer)
//   green  solid   authenticated, sensors live, telemetry flowing
//
// Set -DLEDS_ENABLED=0 in platformio.ini for a board with no LEDs: this
// becomes a no-op and no pins are touched.

#ifndef LEDS_ENABLED
#define LEDS_ENABLED 1
#endif

void ledsInit();

// Call every loop pass: it times the blink itself, with no delay().
void ledsUpdate();
