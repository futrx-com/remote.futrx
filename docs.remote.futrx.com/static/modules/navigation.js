export const initializeNavigation = () => {
  const toggle = document.querySelector("[data-nav-toggle]");

  const sidebar = document.querySelector("[data-sidebar]");
  const page = sidebar?.querySelector('[aria-current="page"]');
  if (page && page.offsetTop + page.offsetHeight > sidebar.clientHeight) {
    sidebar.scrollTop = page.offsetTop - sidebar.clientHeight / 2;
  }
  const sections = document.querySelector(".top-navigation");
  const section = sections?.querySelector('[aria-current="page"]');
  if (section && section.offsetLeft + section.offsetWidth > sections.clientWidth) {
    sections.scrollLeft = section.offsetLeft - (sections.clientWidth - section.offsetWidth) / 2;
  }

  const setOpen = (open) => {
    document.body.classList.toggle("nav-open", open);
    toggle?.setAttribute("aria-expanded", String(open));
  };

  toggle?.addEventListener("click", () => {
    setOpen(!document.body.classList.contains("nav-open"));
  });

  document.querySelectorAll("[data-nav-close]").forEach((button) => {
    button.addEventListener("click", () => setOpen(false));
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") setOpen(false);
  });
};
