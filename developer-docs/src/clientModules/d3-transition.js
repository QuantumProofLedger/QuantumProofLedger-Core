// Mermaid's flowchart tooltips call selection.transition(), which exists only
// after d3-transition has run (it patches d3-selection's prototype). Mermaid
// reaches it through the "d3" package, which is marked side-effect free, so
// webpack can skip that import and hovering a diagram node then throws
// "tooltipElem.transition is not a function". Importing it here guarantees the
// patch is applied on every page.
import 'd3-transition';
