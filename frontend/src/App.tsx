import './App.css'
import { RouterProvider } from "react-router";
import { router } from "./routes";
import { Toaster } from "sonner";
import {
  PhantomProvider,
  darkTheme,
  AddressType,
} from "@phantom/react-sdk";

function App() {
  return (
    <PhantomProvider
      config={{
        providers: ["google", "apple", "injected"], // Enabled auth methods
        appId: "92e42677-9872-447d-8985-14453309ea5d",
        addressTypes: [
          AddressType.ethereum,
          AddressType.solana,
          AddressType.sui,
        ],
        authOptions: {
          redirectUrl: "http://localhost:5173/auth/callback", // Must be whitelisted in Phantom Portal
        },
      }}
      theme={darkTheme}
      appIcon=""
      appName="phantom.com/portal"
    >
      <RouterProvider router={router} />
      <Toaster richColors theme="dark" position="bottom-right" />
    </PhantomProvider>
  );
}

export default App

