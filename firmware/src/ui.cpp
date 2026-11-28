#include "ui.h"
#include "display_oled.h"

DisplayBackend &display() {
    static OledDisplay backend;
    return backend;
}
