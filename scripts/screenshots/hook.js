
// ---------- App Store screenshots ----------
// Appended to app.js by scripts/screenshots/ios.sh, for the build that takes
// the screenshots only. The settings' id says which screen to prepare.
$("searching-note").style.display = "none";
setInterval(() => { $("my-status").textContent = t("status.ready", { where: SHOT_ADDRESS }); }, 100);
if (info.uuid === "{shot-2}") {
  const wait = setInterval(() => {
    const p = peers.find((x) => x.name === "MacBook Pro");
    if (!p) return;
    clearInterval(wait);
    openText(p, info.lang === "it"
      ? "Ci vediamo alle 18:30 in stazione.\nhttps://www.openstreetmap.org"
      : "See you at 6:30 pm at the station.\nhttps://www.openstreetmap.org");
    textSize();
    $("text-input").blur();
  }, 200);
}
// The received text and files are below the devices: scroll down to them.
if (info.uuid === "{shot-4}") setInterval(() => $("transfers").scrollIntoView({ block: "end" }), 300);
