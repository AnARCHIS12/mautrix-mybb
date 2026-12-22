"use strict";
const root = document.documentElement;
const stored = localStorage.getItem("theme");
if (stored) root.dataset.theme = stored;
document.getElementById("theme").addEventListener("click", () => {
  const dark = root.dataset.theme ? root.dataset.theme === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
  root.dataset.theme = dark ? "light" : "dark";
  localStorage.setItem("theme", root.dataset.theme);
});

const side = document.querySelector(".side");
if (side && matchMedia("(max-width: 46rem)").matches) side.open = false;

// Search in the pages of the current language.
const input = document.getElementById("q");
const list = document.getElementById("results");
let pages;
const fold = (s) => s.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();
input.addEventListener("input", async () => {
  const query = fold(input.value.trim());
  list.hidden = query.length < 2;
  if (list.hidden) return;
  pages ??= await (await fetch("search.json")).json();
  const found = pages.filter((p) => fold(p.t + " " + p.x).includes(query));
  list.replaceChildren(...found.map((p) => {
    const item = document.createElement("li");
    const link = document.createElement("a");
    const context = document.createElement("small");
    const at = Math.max(0, fold(p.x).indexOf(query) - 40);
    link.href = p.u;
    link.textContent = p.t;
    context.textContent = p.x.slice(at, at + 100);
    link.append(context);
    item.append(link);
    return item;
  }));
  if (!found.length) {
    const item = document.createElement("li");
    item.className = "none";
    item.textContent = input.dataset.none;
    list.append(item);
  }
});
document.addEventListener("keydown", (e) => { if (e.key === "Escape") list.hidden = true; });
document.addEventListener("click", (e) => { if (!e.target.closest(".search")) list.hidden = true; });

// Table of contents, following the scroll.
const toc = document.querySelector(".toc");
const headings = document.querySelectorAll(".doc .prose h2");
if (toc && headings.length) {
  const title = document.createElement("strong");
  title.textContent = toc.dataset.title;
  toc.append(title);
  const links = [...headings].map((h) => {
    const a = document.createElement("a");
    a.href = "#" + h.id;
    a.textContent = h.textContent;
    toc.append(a);
    return a;
  });
  const follow = () => {
    let current = 0;
    headings.forEach((h, i) => { if (h.getBoundingClientRect().top < 140) current = i; });
    if (innerHeight + scrollY >= document.body.scrollHeight - 4) current = headings.length - 1;
    links.forEach((a, i) => a.classList.toggle("active", i === current));
  };
  addEventListener("scroll", follow, { passive: true });
  follow();
}

for (const pre of document.querySelectorAll(".prose pre")) {
  const button = document.createElement("button");
  const code = pre.textContent;
  button.type = "button";
  button.textContent = "⧉";
  button.setAttribute("aria-label", "Copy");
  button.addEventListener("click", async () => {
    await navigator.clipboard.writeText(code);
    button.textContent = "✓";
  });
  if (navigator.clipboard) pre.append(button);
}
