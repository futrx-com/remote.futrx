// What the app is called. Everything comes from app.json and brand.json.
import app from "../../app.json" with { type: "json" };
import brand from "../brand.json" with { type: "json" };

export const about = {
  name: app.name,
  description: app.description,
  logo: `/icons/icon-192.${brand.version}.png`
};
