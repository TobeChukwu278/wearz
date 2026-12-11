const path = require("node:path");

/** @type {import('tailwindcss').Config} */
module.exports = {
  content: [
    path.join(__dirname, "../../internal/web/views/**/*.templ"),
    path.join(__dirname, "../../internal/web/*.go"),
  ],
  theme: {
    extend: {
      colors: {
        ivory: "#F7F2E9",
        paper: "#FCF9F3",
        charcoal: "#24211C",
        ink: "#1B1915",
        taupe: "#A79783",
        "taupe-deep": "#6F604F",
        sand: "#E7DDCE",
        line: "#D8CCBA",
        muted: "#786A59",
      },
      fontFamily: {
        display: ["Fraunces", "ui-serif", "Georgia", "serif"],
        sans: ["Manrope", "ui-sans-serif", "system-ui", "sans-serif"],
      },
      maxWidth: {
        wrap: "1320px",
      },
    },
  },
  plugins: [],
};
