#pragma once

// The rotating UI: a registry of screens, dwell scheduling and the
// redraw-cadence hint. Adding a screen = one entry in screens.cpp.
void screensReset();             // back to the first screen, restart dwell
void screensAdvanceIfDue();      // rotate when SCREEN_DWELL_MS elapsed
void screensDraw();              // draw the current screen
bool screensNeedsFastRefresh();  // current screen animates: redraw sooner
