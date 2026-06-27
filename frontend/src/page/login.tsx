import { useEffect, useState } from "react";
import { usePhantom, useModal, useSolana, useEthereum } from "@phantom/react-sdk";
import { useNavigate } from "react-router";
import { ShieldCheck, Wallet2, CheckCircle2, ChevronRight, Activity } from "lucide-react";
import { toast } from "sonner";
import bs58 from "bs58";
import { StatefulButton } from "@/components/motion/button/stateful";
import { API_URL } from "@/lib/config";

export default function Login() {
  const { isConnected, addresses } = usePhantom();
  const { solana } = useSolana();
  const { ethereum } = useEthereum();
  const { open } = useModal();
  const navigate = useNavigate();
  
  const [step1State, setStep1State] = useState<"idle" | "loading" | "success" | "error">("idle");
  const [step2State, setStep2State] = useState<"idle" | "loading" | "success" | "error">("idle");

  const [logs, setLogs] = useState<string[]>([
    "System gateway active.",
  ]);

  useEffect(() => {
    if (isConnected) {
      setStep1State("success");
      setLogs(prev => [
        ...prev,
        "Wallet connected successfully.",
        `Networks: ${addresses?.map(a => a.addressType).join(", ")}`
      ]);
    } else {
      setStep1State("idle");
    }
  }, [isConnected, addresses]);

  useEffect(() => {
    const savedUser = localStorage.getItem("polymarket_user");
    const savedToken = localStorage.getItem("polymarket_token");
    if (isConnected && savedUser && savedToken) {
      navigate("/dashboard");
    }
  }, [isConnected, navigate]);

  const handlePhantomConnect = async () => {
    try {
      setStep1State("loading");
      await open();
    } catch (err: any) {
      setStep1State("error");
      toast.error("Wallet connection failed: " + err.message);
    }
  };

  const handlePolymarketLogin = async () => {
    if (!isConnected || !addresses || addresses.length === 0) {
      toast.error("Please connect Phantom wallet first");
      return;
    }

    // Determine the primary address: Ethereum address if available, else Solana
    const evmAddrObj = addresses.find(a => (a.addressType as string) === "ethereum" || (a.addressType as string) === "polygon");
    const primaryAddress = evmAddrObj ? evmAddrObj.address : addresses[0].address;
    const isEVM = primaryAddress.startsWith("0x");

    if (isEVM && !ethereum) {
      toast.error("Ethereum/Polygon provider not found in wallet");
      return;
    }
    if (!isEVM && !solana) {
      toast.error("Solana provider not found");
      return;
    }

    setStep2State("loading");

    setLogs(prev => [
      ...prev,
      "Requesting identity challenge nonce...",
    ]);

    try {
      const connectRes = await fetch(`${API_URL}/api/v1/auth/phantom/connect`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ wallet_address: primaryAddress })
      });

      if (!connectRes.ok) {
        throw new Error(await connectRes.text() || "Failed to fetch challenge nonce");
      }

      const { nonce } = await connectRes.json();

      setLogs(prev => [
        ...prev,
        `Challenge nonce received: ${nonce.slice(0, 16)}...`,
        "Requesting wallet signature on challenge..."
      ]);

      const expectedMessage = `Verify Polymarket Portal Session: ${nonce}`;
      let signature = "";

      if (isEVM) {
        // Sign personal message with EVM provider
        try {
          signature = await ethereum.request({
            method: "personal_sign",
            params: [expectedMessage, primaryAddress],
          });
        } catch (err: any) {
          if (ethereum.signPersonalMessage) {
            signature = await ethereum.signPersonalMessage(expectedMessage, primaryAddress);
          } else {
            throw err;
          }
        }
      } else {
        const signatureBytes = await solana.signMessage(expectedMessage);
        if (typeof signatureBytes === "string") {
          signature = signatureBytes;
        } else if (signatureBytes instanceof Uint8Array) {
          signature = bs58.encode(signatureBytes);
        } else if (signatureBytes && (signatureBytes as any).signature) {
          const rawSig = (signatureBytes as any).signature;
          signature = typeof rawSig === "string" ? rawSig : bs58.encode(rawSig);
        }
      }

      if (!signature) {
        throw new Error("Invalid signature format");
      }

      setLogs(prev => [
        ...prev,
        "Signature generated. Submitting for validation...",
      ]);

      const verifyRes = await fetch(`${API_URL}/api/v1/auth/phantom/verify`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          address: primaryAddress,
          signature: signature,
          message: expectedMessage
        })
      });

      if (!verifyRes.ok) {
        throw new Error(await verifyRes.text() || "Signature verification failed");
      }

      const { token, username } = await verifyRes.json();

      localStorage.setItem("polymarket_token", token);
      localStorage.setItem("polymarket_user", username);

      setLogs(prev => [
        ...prev,
        "Challenge verified successfully.",
        `Authenticated session established as ${username}.`,
        "Launching trading desk..."
      ]);

      setStep2State("success");
      toast.success("Welcome back, " + username);

      setTimeout(() => {
        navigate("/dashboard");
      }, 1000);

    } catch (err: any) {
      setStep2State("error");
      setLogs(prev => [
        ...prev,
        `Authentication halted: ${err.message}`
      ]);
      toast.error("Authentication failed: " + err.message);
    }
  };

  const getPrimaryAddress = () => {
    if (!addresses || addresses.length === 0) return "";
    const addr = addresses[0].address;
    return `${addr.slice(0, 6)}...${addr.slice(-4)}`;
  };

  return (
    <div className="min-h-screen bg-neutral-950 text-neutral-100 flex flex-col items-center justify-center p-6 relative">
      
      {/* Soft gradient background elements */}
      <div className="absolute top-[-10%] left-[-10%] w-[50%] h-[50%] bg-zinc-900/10 rounded-full blur-[120px] pointer-events-none" />
      <div className="absolute bottom-[-10%] right-[-10%] w-[50%] h-[50%] bg-zinc-800/10 rounded-full blur-[120px] pointer-events-none" />

      <div className="w-full max-w-md z-10 space-y-6">
        
        {/* Brand Header */}
        <div className="text-center space-y-2">
          <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full border border-zinc-800 bg-zinc-900/40 text-xs font-medium text-zinc-400 select-none">
            <Activity className="h-3 w-3 text-zinc-500 animate-pulse" />
            Polxdosh Portal
          </div>
          <h1 className="text-3xl font-semibold tracking-tight text-white mt-3">
            Prediction Markets
          </h1>
          <p className="text-sm text-zinc-400">
            Sign in with Phantom to access real-time order matching.
          </p>
        </div>

        {/* Minimal Onboarding Panel */}
        <div className="bg-zinc-900 border border-zinc-800/80 rounded-2xl p-6 shadow-xl space-y-6">
          
          <div className="space-y-4">
            
            {/* Step 1 Block */}
            <div className={`p-4 rounded-xl border transition-all ${
              isConnected 
                ? "bg-zinc-900/50 border-zinc-800" 
                : "bg-zinc-900/80 border-zinc-800"
            }`}>
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                  <div className={`p-2 rounded-lg ${isConnected ? "bg-zinc-800/80 text-white" : "bg-zinc-800/40 text-zinc-500"}`}>
                    <Wallet2 className="h-5 w-5" />
                  </div>
                  <div>
                    <h3 className="font-semibold text-sm text-zinc-200">
                      Step 1: Wallet Connection
                    </h3>
                    <p className="text-xs text-zinc-400 mt-0.5">
                      {isConnected ? `Connected to ${getPrimaryAddress()}` : "Onboard Solana/EVM address"}
                    </p>
                  </div>
                </div>
                {isConnected && (
                  <CheckCircle2 className="h-5 w-5 text-zinc-100" />
                )}
              </div>

              {!isConnected && (
                <StatefulButton
                  state={step1State}
                  onClick={handlePhantomConnect}
                  loadingText="Connecting Wallet..."
                  successText="Connected"
                  className="w-full mt-4 bg-white text-zinc-950 hover:bg-zinc-200 font-semibold text-xs py-2.5 rounded-xl cursor-pointer transition shadow justify-center"
                >
                  Connect Phantom
                </StatefulButton>
              )}
            </div>

            {/* Step 2 Block */}
            <div className={`p-4 rounded-xl border transition-all ${
              isConnected 
                ? "bg-zinc-900/50 border-zinc-800" 
                : "bg-zinc-950/20 border-zinc-900 text-zinc-600"
            }`}>
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                  <div className={`p-2 rounded-lg ${isConnected ? "bg-zinc-800/80 text-zinc-200" : "bg-zinc-900/40 text-zinc-700"}`}>
                    <ShieldCheck className="h-5 w-5" />
                  </div>
                  <div>
                    <h3 className={`font-semibold text-sm ${isConnected ? "text-zinc-200" : "text-zinc-500"}`}>
                      Step 2: Sign Challenge
                    </h3>
                    <p className="text-xs text-zinc-400 mt-0.5">
                      Confirm session ownership signature
                    </p>
                  </div>
                </div>
              </div>

              {isConnected && (
                <StatefulButton
                  state={step2State}
                  onClick={handlePolymarketLogin}
                  loadingText="Verifying signature..."
                  successText="Session Authorized"
                  errorText="Verification failed"
                  className="w-full mt-4 bg-zinc-800 text-zinc-100 hover:bg-zinc-700 font-semibold text-xs py-2.5 rounded-xl cursor-pointer transition border border-zinc-700 justify-center"
                  icon={<ChevronRight className="h-4 w-4 ml-1" />}
                >
                  Authorize Console Session
                </StatefulButton>
              )}
            </div>

          </div>

          {/* Activity/Logs Console (Clean grey design) */}
          <div className="rounded-xl bg-zinc-950 border border-zinc-800 p-4 space-y-2 max-h-36 overflow-y-auto">
            <div className="flex items-center justify-between border-b border-zinc-800/80 pb-2 mb-2">
              <span className="text-[10px] uppercase font-bold tracking-wider text-zinc-500">Gateway Logs</span>
              <span className="h-1.5 w-1.5 rounded-full bg-zinc-500 animate-pulse" />
            </div>
            <div className="font-mono text-[11px] text-zinc-400 space-y-1 select-text">
              {logs.map((log, index) => (
                <div key={index} className="flex gap-2">
                  <span className="text-zinc-650">&gt;</span>
                  <span>{log}</span>
                </div>
              ))}
            </div>
          </div>

        </div>

        <div className="text-center text-xs text-zinc-500 font-medium select-none">
          Secure, cryptographic session onboarding.
        </div>
      </div>
    </div>
  );
}
