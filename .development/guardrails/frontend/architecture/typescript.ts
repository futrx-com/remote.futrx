// The checks run against frontend/ but live outside it, where Node cannot find
// frontend's packages by name. TypeScript is imported by path from
// frontend/node_modules instead (installed by `npm ci` in frontend/).
export { default } from "../../../../frontend/node_modules/typescript/lib/typescript.js";
