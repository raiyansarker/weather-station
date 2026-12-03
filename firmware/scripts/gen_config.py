Import("env")

import base64
import os
import sys

SRC = os.path.join("data", "config.yaml")
OUT = os.path.join("src", "config_generated.h")

def fail(msg):
    sys.stderr.write("gen_config: %s\n" % msg)
    env.Exit(1)

def load(path):
    section = ""
    out = {}
    with open(path, "r") as f:
        for raw in f:
            line = raw.split("#", 1)[0].strip()
            if not line:
                continue
            indent = raw[: len(raw) - len(raw.lstrip())].startswith((" ", "\t"))
            if ":" not in line:
                continue
            key, _, value = line.partition(":")
            key = key.strip()
            value = value.strip()
            if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
                value = value[1:-1]
            if value == "":
                if indent and section:
                    section = section + "." + key
                else:
                    section = key
                continue
            out[section + "." + key] = value
    return out

def get(cfg, key):
    if key not in cfg:
        fail("missing %s in %s" % (key, SRC))
    return cfg[key]

try:
    cfg = load(SRC)
except FileNotFoundError:
    fail("%s not found" % SRC)

device_id = get(cfg, "device.id")
name = get(cfg, "device.name")
location = get(cfg, "device.location")
ssid = get(cfg, "wifi.ssid")
password = get(cfg, "wifi.password")
ws_url = get(cfg, "api.websocket_url")
pkcs8 = get(cfg, "api.auth.private_key_pkcs8")

sensors_enabled = cfg.get("telemetry.sensors.enabled", "true").lower() == "true"
sensors_interval = max(5, int(cfg.get("telemetry.sensors.interval_sec", "60")))
internal_enabled = cfg.get("telemetry.internal.enabled", "true").lower() == "true"
internal_interval = max(5, int(cfg.get("telemetry.internal.interval_sec", "60")))

tls = ws_url.startswith("wss://")
rest = ws_url[6:] if tls else (ws_url[5:] if ws_url.startswith("ws://") else ws_url)
if "/" in rest:
    host, _, path = rest.partition("/")
    path = "/" + path
else:
    host, path = rest, "/"
port = 443 if tls else 80
if ":" in host:
    host, _, port_s = host.partition(":")
    port = int(port_s)

try:
    der = base64.b64decode(pkcs8, validate=True)
except Exception:
    fail("private_key_pkcs8 is not valid base64")
prefix = bytes.fromhex("302e020100300506032b657004220420")
if len(der) != 48 or der[:16] != prefix:
    fail("private_key_pkcs8 is not an Ed25519 PKCS8 key")
seed = der[16:]

def cstr(s):
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"') + '"'

with open(OUT, "w") as f:
    f.write("#pragma once\n\n")
    f.write("#include <stdint.h>\n\n")
    f.write("static const char CONFIG_DEVICE_ID[] = %s;\n" % cstr(device_id))
    f.write("static const char CONFIG_NAME[] = %s;\n" % cstr(name))
    f.write("static const char CONFIG_LOCATION[] = %s;\n" % cstr(location))
    f.write("static const char CONFIG_WIFI_SSID[] = %s;\n" % cstr(ssid))
    f.write("static const char CONFIG_WIFI_PASS[] = %s;\n" % cstr(password))
    f.write("static const char CONFIG_WS_HOST[] = %s;\n" % cstr(host))
    f.write("static const uint16_t CONFIG_WS_PORT = %d;\n" % port)
    f.write("static const char CONFIG_WS_PATH[] = %s;\n" % cstr(path))
    f.write("static const bool CONFIG_WS_TLS = %s;\n" % ("true" if tls else "false"))
    f.write("static const uint8_t CONFIG_SEED[32] = {%s};\n" % ", ".join("0x%02x" % b for b in seed))
    f.write("static const bool CONFIG_SENSORS_ENABLED = %s;\n" % ("true" if sensors_enabled else "false"))
    f.write("static const unsigned CONFIG_SENSORS_INTERVAL_SEC = %d;\n" % sensors_interval)
    f.write("static const bool CONFIG_INTERNAL_ENABLED = %s;\n" % ("true" if internal_enabled else "false"))
    f.write("static const unsigned CONFIG_INTERNAL_INTERVAL_SEC = %d;\n" % internal_interval)

print("gen_config: wrote %s (device=%s)" % (OUT, device_id))
