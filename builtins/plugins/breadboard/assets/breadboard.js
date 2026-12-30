// breadboard: opts the drawing into the figure view (zoom, pan, Expand). The sanitiser keeps data-zen-*
// attributes out of a plugin's HTML, so the script sets it. The steps are the steps plugin's work.
const MARK = "data-zen-zoomable";

export default {
  mount(wrapper) {
    const figures = [...wrapper.querySelectorAll(".zen-breadboard-figure")];
    for (const f of figures) f.setAttribute(MARK, "");
    return () => {
      for (const f of figures) f.removeAttribute(MARK);
    };
  },
};
