"""Stands in for the other devices in the screenshots.

announce NET      sends the pings of three computers, from NET.20, .30, .40
relay NET.H RATE  passes one connection at a time from port 41818 to the
                  app, coming from NET.H, at RATE bytes per second
"""
import json, socket, sys, time

if sys.argv[1] == "announce":
    net = sys.argv[2]
    out = []
    for n, name, system in ((20, "MacBook Pro", "osx"), (30, "Office PC", "windows"), (40, "iMac", "osx")):
        s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        s.bind((f"{net}.{n}", 0))
        ping = {"uuid": f"{{demo-{n}}}", "name": name, "operating_system": system, "port": "40818", "uses_tls": False}
        out.append((s, json.dumps(ping).encode()))
    while True:
        for s, data in out:
            s.sendto(data, ("127.0.0.1", 40816))
        time.sleep(1)

source, rate = sys.argv[2], int(sys.argv[3])
srv = socket.socket()
srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
srv.bind(("127.0.0.1", 41818))
srv.listen()
while True:
    a, _ = srv.accept()
    try:
        b = socket.create_connection(("127.0.0.1", 40818), source_address=(source, 0))
        began, sent = time.time(), 0
        a.settimeout(0.5)
        while True:
            try:
                data = a.recv(65536)
            except TimeoutError:
                break  # everything is sent: the answer comes next
            if not data:
                break
            b.sendall(data)
            sent += len(data)
            time.sleep(max(0, sent / rate - (time.time() - began)))
        a.settimeout(None)
        while data := b.recv(65536):
            a.sendall(data)
        b.close()
    except OSError as e:
        print("relay:", e, flush=True)
    a.close()
