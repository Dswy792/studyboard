try {
  var t = localStorage.getItem("sb.theme");
  document.documentElement.dataset.theme =
    t === "light" || t === "dark"
      ? t
      : matchMedia("(prefers-color-scheme: dark)").matches
        ? "dark"
        : "light";
} catch (e) {}
