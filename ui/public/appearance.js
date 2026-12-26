(() => {
  let pref;
  try {
    pref = localStorage.getItem("appearance");
  } catch {}
  document.documentElement.dataset.theme = ["light", "dark"].includes(pref)
    ? pref
    : "system";
})();
