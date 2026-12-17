package com.wails.app;

import android.content.Context;
import android.net.wifi.WifiManager;
import android.util.Log;

/**
 * NitroGo addition to the Wails Android host.
 *
 * NitroGo finds other devices through UDP broadcast packets. To save
 * battery, many phones drop broadcast and multicast packets addressed to
 * apps unless the app holds a Wi-Fi "multicast lock". The lock is held while
 * the activity exists and released when it is destroyed.
 */
final class NitroGoNetwork {
    private static final String TAG = "NitroGo";
    private static WifiManager.MulticastLock lock;

    private NitroGoNetwork() {}

    static void acquire(Context context) {
        try {
            WifiManager wifi = (WifiManager) context.getApplicationContext()
                    .getSystemService(Context.WIFI_SERVICE);
            if (wifi == null) {
                return;
            }
            if (lock == null) {
                lock = wifi.createMulticastLock("nitrogo-discovery");
                lock.setReferenceCounted(false);
            }
            lock.acquire();
        } catch (Exception e) {
            Log.w(TAG, "Could not acquire the multicast lock: " + e);
        }
    }

    static void release() {
        try {
            if (lock != null && lock.isHeld()) {
                lock.release();
            }
        } catch (Exception e) {
            Log.w(TAG, "Could not release the multicast lock: " + e);
        }
    }
}
