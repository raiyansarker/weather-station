// ESP32 + AHT20/BMP280 board -> 1.3" OLED (I2C) -> wss://api.weather.raiyansarker.com
//
// One source file, one config file: build and flash with
//
//   pio run -t upload          (add --upload-port /dev/cu.usbserial-XXXX if needed)
//   pio device monitor         (115200 baud)
//
// Board: esp32doit-devkit-v1 in platformio.ini — a plain ESP32 DevKit V1 /
//        NodeMCU-32S / WROOM-32, 4 MB flash. Libraries are declared there too, so
//        there is nothing to install by hand.
//
//   Wiring: SDA -> GPIO22, SCL -> GPIO21, VCC -> 3.3V, GND -> GND
//           (sensor and OLED share the same two pins)
//
// Screen:  row 1 = temperature, H (humidity), P (pressure)
//          below = graph of recent temperature readings (auto-scaled)
//
// Network: connects to Wi-Fi, opens the device WebSocket, identifies itself with
//          a device_id only (the API's ingest is unauthenticated: no key, no
//          signature), then pushes a telemetry frame every TELEMETRY_MS.
//          No status indicator anywhere: the socket either pushes or it does not.
//          Answers the server's ping probes, and the admin panel's ping and
//          reboot commands.
//
// Layout is computed from the real font metrics, so nothing overlaps or runs off the 128x64 screen.

#include <Wire.h>
#include <WiFi.h>
#include <WebSocketsClient.h>
#include <Adafruit_AHTX0.h>
#include <Adafruit_BMP280.h>
#include <U8g2lib.h>

// Most 1.3" OLEDs are SH1106. If yours is SSD1306, comment this line and uncomment the next.
U8G2_SH1106_128X64_NONAME_F_HW_I2C display(U8G2_R0, U8X8_PIN_NONE);
// U8G2_SSD1306_128X64_NONAME_F_HW_I2C display(U8G2_R0, U8X8_PIN_NONE);

#define TEMP_FONT  u8g2_font_logisoso16_tf   // temperature + "C"
#define SMALL_FONT u8g2_font_6x10_tr         // H and P
#define LABEL_FONT u8g2_font_5x7_tr          // graph min / max labels

// ---- Wi-Fi ----
const char *WIFI_SSID = "FFFFFF";
const char *WIFI_PASS = "2240642204";

// ---- API ----
// wss:// -> port 443; the WebSocket client falls back to setInsecure() when no
// CA is given, which is fine: the device only pushes, nothing is trusted in reply.
const char *WS_HOST   = "api.weather.raiyansarker.com";
const int   WS_PORT   = 443;
const char *WS_PATH   = "/ws/devices";
const char *DEVICE_ID = "home-test-1";      // must exist in devices with status='active'

// ---- Tuning ----
const unsigned long HISTORY_MS   = 1000;    // how often a point is added to the graph (1000 = 1 per second)
const unsigned long TELEMETRY_MS = 5000;    // how often a frame is pushed to the API
const float MIN_SPAN = 1.0;                 // graph never zooms tighter than this many degrees

// ---- Graph geometry ----
const int SCREEN_W = 128, SCREEN_H = 64;
const int PLOT_X = 22;                       // left edge of graph frame (labels live to its left)
const int HIST_N = SCREEN_W - PLOT_X - 2;    // one point per pixel inside the frame = 104

Adafruit_AHTX0 aht;
Adafruit_BMP280 bmp;
bool ahtOk = false, bmpOk = false;

WebSocketsClient ws;

float hist[HIST_N];
int histCount = 0;                           // number of valid points (0..HIST_N)
unsigned long lastHist = 0;
unsigned long lastTelemetry = 0;

int yTemp;                                   // baseline of row 1
int gTop, gBottom;                           // graph frame top / bottom (inclusive)

void computeLayout() {
  display.setFont(TEMP_FONT);
  int asc = display.getAscent();
  int desc = -display.getDescent();
  yTemp = asc;                               // top of digits at y = 0
  int rowBottom = yTemp + desc;
  gTop = rowBottom + 2;
  gBottom = SCREEN_H - 1;

  display.setFont(LABEL_FONT);
  int lAsc = display.getAscent(), lDesc = -display.getDescent();
  int gH = gBottom - gTop + 1;
  bool ok = gH >= 2 * (lAsc + lDesc) + 4;    // two labels must fit in the graph height

  Serial.printf("Layout: row1 0..%d | graph y %d..%d (h=%d) | %s\n",
                rowBottom, gTop, gBottom, gH, ok ? "OK" : "TOO TIGHT");
}

void checkWidth() {
  display.setFont(TEMP_FONT);
  int w = display.getStrWidth("88.8") + 4 + 6 + display.getStrWidth("C");
  display.setFont(SMALL_FONT);
  w += 4 + display.getStrWidth("H100") + 5 + display.getStrWidth("P1100");
  Serial.printf("Row 1 worst-case width: %d of %d px | %s\n", w, SCREEN_W, w <= SCREEN_W ? "OK" : "TOO WIDE");
}

void addHistory(float v) {
  if (isnan(v)) return;
  if (histCount < HIST_N) {
    hist[histCount++] = v;
  } else {
    memmove(hist, hist + 1, sizeof(float) * (HIST_N - 1));   // scroll left
    hist[HIST_N - 1] = v;
  }
}

void drawGraph() {
  int fx = PLOT_X, fw = SCREEN_W - PLOT_X, fh = gBottom - gTop + 1;
  display.drawFrame(fx, gTop, fw, fh);
  if (histCount < 2) return;

  float mn = hist[0], mx = hist[0];
  for (int i = 1; i < histCount; i++) {
    if (hist[i] < mn) mn = hist[i];
    if (hist[i] > mx) mx = hist[i];
  }
  if (mx - mn < MIN_SPAN) {                  // avoid blowing up sensor noise
    float mid = (mx + mn) / 2.0;
    mn = mid - MIN_SPAN / 2.0;
    mx = mid + MIN_SPAN / 2.0;
  }

  // Labels (max at top-left, min at bottom-left), always outside the frame
  char buf[12];
  display.setFont(LABEL_FONT);
  snprintf(buf, sizeof(buf), "%.1f", mx);
  display.drawStr(0, gTop + display.getAscent(), buf);
  snprintf(buf, sizeof(buf), "%.1f", mn);
  display.drawStr(0, SCREEN_H - 1 + display.getDescent(), buf);

  // Line (kept 1px inside the frame on every side)
  int innerTop = gTop + 2, innerBottom = gBottom - 2;
  int innerH = innerBottom - innerTop;
  int px = 0, py = 0;
  for (int i = 0; i < histCount; i++) {
    int x = fx + 1 + i;
    int y = innerBottom - (int)((hist[i] - mn) / (mx - mn) * innerH + 0.5);
    if (i > 0) display.drawLine(px, py, x, y);
    px = x; py = y;
  }
}

// ---- Network ----

void connectWifi() {
  WiFi.mode(WIFI_STA);
  WiFi.setAutoReconnect(true);
  WiFi.begin(WIFI_SSID, WIFI_PASS);
  Serial.printf("WiFi: joining %s", WIFI_SSID);
  unsigned long start = millis();
  while (WiFi.status() != WL_CONNECTED && millis() - start < 20000) {
    delay(500);
    Serial.print(".");
  }
  if (WiFi.status() == WL_CONNECTED) {
    Serial.printf(" ip=%s\n", WiFi.localIP().toString().c_str());
  } else {
    // Not fatal: the client keeps retrying from ws.loop() in the main loop.
    Serial.println(" not connected yet, carrying on");
  }
}

// The server's frames are a fixed shape, so a pair of lookups is enough; a JSON
// library would cost more flash than parsing a ping.
bool jsonString(const char *json, const char *key, char *out, size_t cap) {
  char pattern[24];
  snprintf(pattern, sizeof(pattern), "\"%s\":\"", key);
  const char *p = strstr(json, pattern);
  if (!p) return false;
  p += strlen(pattern);
  size_t i = 0;
  while (*p && *p != '"' && i + 1 < cap) out[i++] = *p++;
  if (*p != '"') return false;
  out[i] = '\0';
  return true;
}

void sendCommandResult(const char *id, bool ok, const char *error) {
  char frame[192];
  if (ok) {
    snprintf(frame, sizeof(frame), "{\"type\":\"command_result\",\"id\":\"%s\",\"ok\":true}", id);
  } else {
    snprintf(frame, sizeof(frame),
             "{\"type\":\"command_result\",\"id\":\"%s\",\"ok\":false,\"error\":\"%s\"}", id, error);
  }
  ws.sendTXT(frame);
  Serial.printf("WS >> %s\n", frame);
}

// ping  -> pong, so the server can time the round trip itself (it matches the id
//          against the probe it recorded) and the panel gets a latency figure.
// command -> acked, and reboot actually restarts. Anything else is refused, so
//          the panel is not left waiting for an answer that never comes.
void handleFrame(const char *msg) {
  char id[40];

  if (strstr(msg, "\"type\":\"ping\"")) {
    if (!jsonString(msg, "id", id, sizeof(id))) return;
    const char *t = strstr(msg, "\"ts\":");
    unsigned long ts = t ? strtoul(t + 5, nullptr, 10) : millis();   // echo it back unchanged
    char frame[96];
    snprintf(frame, sizeof(frame), "{\"type\":\"pong\",\"id\":\"%s\",\"ts\":%lu}", id, ts);
    ws.sendTXT(frame);
    return;
  }

  if (!strstr(msg, "\"type\":\"command\"")) return;
  char name[24];
  if (!jsonString(msg, "id", id, sizeof(id)) || !jsonString(msg, "name", name, sizeof(name))) return;

  if (strcmp(name, "ping") == 0) {
    sendCommandResult(id, true, "");
  } else if (strcmp(name, "reboot") == 0) {
    Serial.println("WS: reboot command, restarting");
    sendCommandResult(id, true, "");
    delay(200);                        // let the ack leave the socket before the radio drops
    ESP.restart();
  } else {
    sendCommandResult(id, false, "unknown command");   // set_telemetry_interval is not implemented here
  }
}

void onWsEvent(WStype_t type, uint8_t *payload, size_t len) {
  switch (type) {
    case WStype_CONNECTED: {
      // Identity only: the API's ingest asks for a device_id and nothing else.
      char auth[96];
      snprintf(auth, sizeof(auth), "{\"type\":\"auth\",\"device_id\":\"%s\"}", DEVICE_ID);
      ws.sendTXT(auth);
      Serial.printf("WS: connected, sent %s\n", auth);
      break;
    }
    case WStype_DISCONNECTED:
      Serial.println("WS: disconnected, retrying");
      break;
    case WStype_TEXT: {
      char msg[256];                   // the library does not promise a terminator
      snprintf(msg, sizeof(msg), "%.*s", (int)len, (const char *)payload);
      Serial.printf("WS << %s\n", msg);
      handleFrame(msg);
      break;
    }
    default:
      break;
  }
}

// Nothing to send without a temperature: NaN would go out as "nan", which is not
// JSON, and the API would drop the whole frame.
void sendTelemetry(float t, float h, float p) {
  if (isnan(t)) return;
  if (!ws.isConnected()) return;

  char frame[192];
  snprintf(frame, sizeof(frame),
           "{\"type\":\"telemetry\",\"temperature_c\":%.1f,"
           "\"relative_humidity_pct\":%.1f,\"pressure_hpa\":%.1f,\"light_level\":0}",
           t, isnan(h) ? 0.0f : h, isnan(p) ? 0.0f : p);

  if (ws.sendTXT(frame)) Serial.printf("WS >> %s\n", frame);
}

void setup() {
  Serial.begin(115200);
  Wire.begin(22, 21);                        // SDA = GPIO22, SCL = GPIO21
  Wire.setClock(400000);                     // fast I2C: faster screen redraws

  display.begin();
  computeLayout();
  checkWidth();

  ahtOk = aht.begin();
  bmpOk = bmp.begin(0x77) || bmp.begin(0x76);

  if (bmpOk) {                               // fastest BMP280 settings: 1x sampling, no filter, 0.5 ms standby
    bmp.setSampling(Adafruit_BMP280::MODE_NORMAL,
                    Adafruit_BMP280::SAMPLING_X1,
                    Adafruit_BMP280::SAMPLING_X1,
                    Adafruit_BMP280::FILTER_OFF,
                    Adafruit_BMP280::STANDBY_MS_1);
  }
  Wire.setClock(400000);                     // some libraries reset the clock in begin()

  connectWifi();

  ws.beginSSL(WS_HOST, WS_PORT, WS_PATH);
  ws.onEvent(onWsEvent);
  ws.setReconnectInterval(3000);             // drop the socket, reconnect a moment later
  ws.enableHeartbeat(15000, 3000, 2);        // ping, pong timeout, retries
}

void loop() {
  ws.loop();                                 // reconnect + keepalive are timed from here

  float temp = NAN, hum = NAN, pres = NAN;

  if (ahtOk) {
    sensors_event_t h, t;
    aht.getEvent(&h, &t);                    // AHT20 needs ~80 ms per measurement (hardware limit)
    temp = t.temperature;
    hum = h.relative_humidity;
  }
  if (bmpOk) {
    pres = bmp.readPressure() / 100.0;       // hPa
    if (isnan(temp)) temp = bmp.readTemperature();
  }

  if (millis() - lastHist >= HISTORY_MS) {
    lastHist = millis();
    addHistory(temp);
  }

  if (millis() - lastTelemetry >= TELEMETRY_MS) {
    lastTelemetry = millis();
    sendTelemetry(temp, hum, pres);
  }

  Serial.printf("T=%.2fC H=%.1f%% P=%.1fhPa\n", temp, hum, pres);

  char buf[16];
  display.clearBuffer();

  // ---- Row 1: temperature, H, P (all on the same baseline) ----
  display.setFont(TEMP_FONT);
  if (isnan(temp)) snprintf(buf, sizeof(buf), "--.-");
  else snprintf(buf, sizeof(buf), "%.1f", temp);
  int x = 0;
  display.drawStr(x, yTemp, buf);
  x += display.getStrWidth(buf) + 4;
  display.drawCircle(x + 2, 3, 2);           // degree sign
  x += 6;
  display.drawStr(x, yTemp, "C");
  x += display.getStrWidth("C") + 4;

  display.setFont(SMALL_FONT);
  if (isnan(hum)) snprintf(buf, sizeof(buf), "H--");
  else snprintf(buf, sizeof(buf), "H%.0f", hum);
  display.drawStr(x, yTemp, buf);
  x += display.getStrWidth(buf) + 5;

  if (isnan(pres)) snprintf(buf, sizeof(buf), "P--");
  else snprintf(buf, sizeof(buf), "P%.0f", pres);
  display.drawStr(x, yTemp, buf);

  // ---- Graph of past temperature ----
  drawGraph();

  display.sendBuffer();
  // no delay: loop runs as fast as the sensors and screen allow
}
