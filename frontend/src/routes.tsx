import { createBrowserRouter } from "react-router";
import Dashboard from "./page/dashboard";
import Login from "./page/login";
import Settings from "./page/settings";

export const router = createBrowserRouter([
  {
    path: "/",
    Component: Login,
  },
  {
    path: "/dashboard",
    Component: Dashboard,
    children: [
      { path: "settings", Component: Settings },
    ],
  },
]);

