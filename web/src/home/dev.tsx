import { createRoot } from "react-dom/client";

import "@/i18n";

import { HomePage } from "./HomePage";

createRoot(document.getElementById("home")!).render(<HomePage open={!location.search.includes("closed")} />);
