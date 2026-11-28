#include "ui.h"
#include "config.h"

#if DISPLAY_MODEL == DISPLAY_MODEL_LCD1604
#include "display_lcd.h"
#else
#include "display_oled.h"
#endif

DisplayBackend &display() {
#if DISPLAY_MODEL == DISPLAY_MODEL_LCD1604
    static LcdDisplay backend;
#else
    static OledDisplay backend;
#endif
    return backend;
}
