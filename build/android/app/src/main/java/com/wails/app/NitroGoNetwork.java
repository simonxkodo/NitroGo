package com.wails.app;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.wifi.WifiManager;
import android.util.Log;
import android.webkit.JavascriptInterface;

import java.net.Inet4Address;

/**
 * NitroGo addition to the Wails Android host.
 *
 * NitroGo finds other devices through UDP broadcast packets. To save
 * battery, many phones drop broadcast and multicast packets addressed to
 * apps unless the app holds a Wi-Fi "multicast lock". The lock is held while
 * the activity exists and released when it is destroyed.
 *
 * The interface sees an instance as window.nitrogoNetwork.
 */
final class NitroGoNetwork {
    private static final String TAG = "NitroGo";
    private static WifiManager.MulticastLock lock;

    private final Context context;

    NitroGoNetwork(Context context) {
        this.context = context.getApplicationContext();
    }

    /**
     * The IPv4 address and prefix length on the Wi-Fi (or cable), such as
     * "192.168.1.5/24"; "" when there is none. Never the mobile network or a
     * VPN: "Search the network" must not send anything there.
     */
    @JavascriptInterface
    public String wifi() {
        try {
            ConnectivityManager cm = (ConnectivityManager) context.getSystemService(Context.CONNECTIVITY_SERVICE);
            for (Network n : cm.getAllNetworks()) {
                NetworkCapabilities c = cm.getNetworkCapabilities(n);
                LinkProperties p = cm.getLinkProperties(n);
                if (c == null || p == null || c.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
                        || !(c.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                            || c.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET))) {
                    continue;
                }
                for (LinkAddress a : p.getLinkAddresses()) {
                    if (a.getAddress() instanceof Inet4Address) {
                        return a.getAddress().getHostAddress() + "/" + a.getPrefixLength();
                    }
                }
            }
        } catch (Exception e) {
            Log.w(TAG, "Could not read the Wi-Fi address: " + e);
        }
        return "";
    }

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
