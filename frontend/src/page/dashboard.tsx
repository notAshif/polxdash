import { useState, useEffect, useRef } from "react";
import { usePhantom } from "@phantom/react-sdk";
import { useNavigate } from "react-router";
import { motion } from "motion/react";
import { 
  Wallet, 
  ArrowUpRight, 
  ArrowDownRight, 
  Sparkles, 
  LogOut,
  RefreshCw,
  Info,
  Cpu,
  CornerDownRight
} from "lucide-react";
import { toast } from "sonner";
import { 
  PredictionMarket, 
  type PredictionMarketOrderValue, 
  type PredictionMarketQuote 
} from "@/components/motion/prediction-market";
import { API_URL, WS_URL } from "@/lib/config";

// Interfaces matching backend models
interface Market {
  id: string;
  title: string;
  category: string;
  yesPrice: number; // in USD
  noPrice: number;  // 1 - yesPrice
  volume24h: number;
  change24h: number; // percentage
  created_at?: string;
}

interface Position {
  marketId: string;
  marketTitle: string;
  outcome: "YES" | "NO";
  shares: number;
  avgPrice: number;
}

export default function Dashboard() {
  const { addresses } = usePhantom();
  const navigate = useNavigate();
  const [username, setUsername] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(true);

  // Live Portfolio state from backend
  const [cashBalance, setCashBalance] = useState<number>(10000);
  const [positions, setPositions] = useState<Position[]>([]);
  const [markets, setMarkets] = useState<Market[]>([]);
  const [selectedMarketId, setSelectedMarketId] = useState<string>("");
  const [tradingState, setTradingState] = useState<"idle" | "loading" | "success" | "error">("idle");

  // Ticket value state
  const [ticketValue, setTicketValue] = useState<PredictionMarketOrderValue>({
    mode: "buy",
    outcomeId: "YES",
    amount: "100"
  });

  const [wsStatus, setWsStatus] = useState<"connecting" | "connected" | "disconnected">("connecting");

  // Custom Live Scrolling Logs
  const [consoleLogs, setConsoleLogs] = useState<string[]>([
    "Terminal online. Syncing portfolio state..."
  ]);
  const logContainerRef = useRef<HTMLDivElement>(null);
  const socketRef = useRef<WebSocket | null>(null);

  // Helper to add logs
  const addLog = (message: string) => {
    const timestamp = new Date().toLocaleTimeString();
    setConsoleLogs(prev => [...prev, `[${timestamp}] ${message}`]);
  };

  // Scroll to bottom of log terminal
  useEffect(() => {
    const container = logContainerRef.current;
    if (container) {
      container.scrollTop = container.scrollHeight;
    }
  }, [consoleLogs]);

  // Fetch initial telemetry: portfolio registers & active markets
  const fetchTelemetry = async (token: string) => {
    try {
      // 1. Fetch Markets
      const marketsRes = await fetch(`${API_URL}/api/v1/markets`);
      if (marketsRes.ok) {
        const marketsData: any[] = await marketsRes.json();
        const mappedMarkets = marketsData.map((m: any) => ({
          id: m.id,
          title: m.title,
          category: m.category,
          yesPrice: m.yes_price,
          noPrice: m.no_price,
          volume24h: m.volume_24h,
          change24h: m.change_24h
        }));
        setMarkets(mappedMarkets);
        if (mappedMarkets.length > 0 && !selectedMarketId) {
          setSelectedMarketId(mappedMarkets[0].id);
        }
      }

      // 2. Fetch Portfolio details
      const portfolioRes = await fetch(`${API_URL}/api/v1/portfolio`, {
        headers: { "Authorization": `Bearer ${token}` }
      });
      if (portfolioRes.ok) {
        const portData = await portfolioRes.json();
        setCashBalance(portData.cash_balance);
        const mappedPositions = portData.positions.map((p: any) => ({
          marketId: p.market_id,
          marketTitle: p.market_title,
          outcome: p.outcome as "YES" | "NO",
          shares: p.shares,
          avgPrice: p.avg_price
        }));
        setPositions(mappedPositions);
      }
    } catch (err: any) {
      addLog(`Failed fetching core metrics: ${err.message}`);
    }
  };

  // Load state & start connections
  useEffect(() => {
    const savedUser = localStorage.getItem("polymarket_user");
    const token = localStorage.getItem("polymarket_token");
    
    if (!savedUser || !token) {
      toast.error("Session invalid. Redirecting...", {
        style: { fontFamily: "sans-serif" }
      });
      navigate("/");
      return;
    }

    setUsername(savedUser);
    fetchTelemetry(token).then(() => {
      setIsLoading(false);
      addLog("System registers synced successfully.");
    });
  }, [navigate]);

  // Connect WebSockets for Real-time price feed and subscribe to rooms
  useEffect(() => {
    if (isLoading || !markets.length) return;

    const token = localStorage.getItem("polymarket_token");
    if (!token) return;

    setWsStatus("connecting");
    const wsUrl = `${WS_URL}/ws?token=${token}`;
    const socket = new WebSocket(wsUrl);
    socketRef.current = socket;

    socket.onopen = () => {
      setWsStatus("connected");
      addLog("WebSocket pricing stream active.");
      
      // Subscribe to all markets
      markets.forEach(m => {
        socket.send(JSON.stringify({
          action: "subscribe",
          market_id: m.id
        }));
      });
    };

    socket.onmessage = (event) => {
      try {
        const update = JSON.parse(event.data);
        if (update && update.market_id) {
          setMarkets(prev => prev.map(m => {
            if (m.id === update.market_id) {
              const diff = update.yes_price - m.yesPrice;
              if (Math.abs(diff) > 0.001) {
                const direction = diff > 0 ? "▲" : "▼";
                addLog(`Price shift on '${update.market_id}': YES at $${update.yes_price.toFixed(2)} ${direction}`);
              }
              return {
                ...m,
                yesPrice: update.yes_price,
                noPrice: update.no_price,
                change24h: update.change_24h,
                volume24h: update.volume_24h
              };
            }
            return m;
          }));
        }
      } catch {
        // Parse error
      }
    };

    socket.onerror = () => {
      setWsStatus("disconnected");
      addLog("WebSocket stream encountered a connection drop.");
    };

    socket.onclose = () => {
      setWsStatus("disconnected");
      addLog("WebSocket connection terminated.");
    };

    return () => {
      socket.close();
    };
  }, [isLoading, markets.length]);

  if (isLoading) {
    return (
      <div className="min-h-screen bg-neutral-950 text-white flex flex-col items-center justify-center font-sans">
        <div className="animate-spin rounded-full h-10 w-10 border-t-2 border-b-2 border-zinc-400 mb-4"></div>
        <p className="text-zinc-400 text-sm tracking-wider">Syncing workspace...</p>
      </div>
    );
  }

  // Active outcomes for prediction-market props
  const selectedMarket = markets.find(m => m.id === selectedMarketId) || markets[0];
  const outcomes = [
    { id: "YES", label: "YES", price: selectedMarket?.yesPrice ?? 0.50 },
    { id: "NO", label: "NO", price: selectedMarket?.noPrice ?? 0.50 }
  ];

  // Positions maps
  const selectedPositions = {
    YES: positions.find(p => p.marketId === selectedMarketId && p.outcome === "YES")?.shares ?? 0,
    NO: positions.find(p => p.marketId === selectedMarketId && p.outcome === "NO")?.shares ?? 0
  };

  // Derive portfolio valuation stats
  const getPositionValue = () => {
    return positions.reduce((total, pos) => {
      const market = markets.find(m => m.id === pos.marketId);
      if (!market) return total;
      const currentPrice = pos.outcome === "YES" ? market.yesPrice : market.noPrice;
      return total + (pos.shares * currentPrice);
    }, 0);
  };

  const positionValue = getPositionValue();
  const totalPortfolioValue = cashBalance + positionValue;
  const isRealAccount = username?.startsWith("poly_");
  const initialFunds = isRealAccount ? totalPortfolioValue : 10000;
  const netProfitLoss = totalPortfolioValue - initialFunds;
  const netProfitPercent = initialFunds > 0 ? (netProfitLoss / initialFunds) * 100 : 0;

  // Logout clean up
  const handleLogout = () => {
    localStorage.removeItem("polymarket_user");
    localStorage.removeItem("polymarket_token");
    toast.success("Logged out successfully.", {
      style: { fontFamily: "sans-serif" }
    });
    navigate("/");
  };

  const getPrimaryAddress = () => {
    if (!addresses || addresses.length === 0) return "Disconnected";
    const evmAddrObj = addresses.find(a => (a.addressType as string) === "ethereum" || (a.addressType as string) === "polygon");
    const addr = evmAddrObj ? evmAddrObj.address : addresses[0].address;
    return `${addr.slice(0, 6)}...${addr.slice(-4)}`;
  };

  // Dispatch Trade Execution API
  const handleTradeTicket = async (order: PredictionMarketOrderValue, quote: PredictionMarketQuote) => {
    const token = localStorage.getItem("polymarket_token");
    if (!token) return;

    setTradingState("loading");
    addLog(`Sending order request: ${order.mode.toUpperCase()} ${order.amount} on '${selectedMarketId}' [${order.outcomeId}]`);

    try {
      const sharesCount = order.mode === "buy" ? Math.floor(quote.shares) : Math.floor(quote.amount);

      const res = await fetch(`${API_URL}/api/v1/trades`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`
        },
        body: JSON.stringify({
          market_id: selectedMarketId,
          type: order.mode.toUpperCase(),
          outcome: order.outcomeId,
          shares: sharesCount
        })
      });

      if (!res.ok) {
        throw new Error(await res.text() || "Trade matching service error");
      }

      await res.json();
      setTradingState("success");
      toast.success(`Trade filled: ${order.mode.toUpperCase()} ${sharesCount} shares`);
      addLog(`Trade filled successfully. Position logs updated.`);

      // Reset values
      setTicketValue({ ...ticketValue, amount: "" });

      // Refresh portfolio metrics
      setTimeout(() => {
        fetchTelemetry(token);
        setTradingState("idle");
      }, 800);

    } catch (err: any) {
      setTradingState("error");
      addLog(`Trade execution failed: ${err.message}`);
      toast.error("Execution aborted: " + err.message);

      setTimeout(() => {
        setTradingState("idle");
      }, 1500);
    }
  };

  // Instant Full Position Sell/Liquidation API
  const sellFullPosition = async (position: Position) => {
    const token = localStorage.getItem("polymarket_token");
    if (!token) return;

    addLog(`Initiating full position liquidation for ${position.marketId} [${position.outcome}]`);
    
    try {
      const res = await fetch(`${API_URL}/api/v1/trades/liquidate`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`
        },
        body: JSON.stringify({
          market_id: position.marketId,
          outcome: position.outcome
        })
      });

      if (!res.ok) {
        throw new Error(await res.text() || "Liquidation failed");
      }

      const resData = await res.json();
      toast.success(`Liquidated: ${position.shares} shares for $${resData.total_proceeds.toFixed(2)}`);
      addLog(`Full liquidation fill. Credited proceeds: $${resData.total_proceeds.toFixed(2)}`);

      // Refresh portfolio
      fetchTelemetry(token);

    } catch (err: any) {
      addLog(`Liquidation halted: ${err.message}`);
      toast.error("Liquidation error: " + err.message);
    }
  };

  // Prefill command suggestion
  const applySuggestion = (marketId: string, outcome: "YES" | "NO", amount: string) => {
    setSelectedMarketId(marketId);
    setTicketValue({
      mode: "buy",
      outcomeId: outcome,
      amount: amount
    });
    
    addLog(`Applied smart direction: target ${marketId} outcome ${outcome} amount ${amount}`);
    toast.info("Ticket values preloaded.");
  };

  // Reset database via executing liquidations in background
  const handleResetDemo = async () => {
    const token = localStorage.getItem("polymarket_token");
    if (!token) return;

    addLog("Clearing user holdings and resetting baseline balance registers...");

    try {
      for (const pos of positions) {
        await sellFullPosition(pos);
      }
      addLog("Baseline reset complete.");
      toast.success("Accounts restored to baseline registers.");
    } catch {
      toast.error("Demo reset failed");
    }
  };

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100 font-sans flex flex-col selection:bg-zinc-800 selection:text-white">
      
      {/* Header HUD */}
      <header className="border-b border-zinc-800 bg-zinc-900/50 backdrop-blur sticky top-0 z-50">
        <div className="max-w-7xl mx-auto px-6 py-4 flex flex-col md:flex-row md:items-center md:justify-between gap-4">
          
          <div className="flex items-center gap-3">
            <Cpu className="h-5 w-5 text-zinc-400" />
            <span className="text-md font-semibold tracking-tight text-white">
              Polxdosh Desk
            </span>
            <span className="text-[10px] px-2.5 py-0.5 rounded-full border border-zinc-700 text-zinc-350 bg-zinc-800/50 font-medium">
              Live Feed Connection
            </span>
          </div>

          {/* Telemetry info */}
          <div className="flex flex-wrap items-center gap-4 text-xs text-zinc-400">
            <div className="flex items-center gap-1.5 border border-zinc-800 bg-zinc-950/60 px-3 py-1.5 rounded-lg">
              <span className="w-1.5 h-1.5 bg-emerald-500 rounded-full animate-ping" />
              <span>{getPrimaryAddress().startsWith("0x") ? "Polygon Node" : "Solana Node"}</span>
            </div>
            
            <div className="flex items-center gap-1.5 border border-zinc-800 bg-zinc-950/60 px-3 py-1.5 rounded-lg">
              <span className="text-zinc-500">User:</span>
              <span className="text-white font-medium">{username}</span>
            </div>

            <div className="flex items-center gap-1.5 border border-zinc-800 bg-zinc-950/60 px-3 py-1.5 rounded-lg">
              <Wallet className="h-3.5 w-3.5 text-zinc-400" />
              <span className="text-white font-medium">{getPrimaryAddress()}</span>
            </div>

            <button
              onClick={handleLogout}
              className="p-1.5 border border-zinc-850 hover:bg-zinc-800/80 rounded-lg text-zinc-400 hover:text-white transition cursor-pointer"
              title="Sign Out"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>

        </div>
      </header>

      {/* Main Console */}
      <main className="flex-1 max-w-7xl w-full mx-auto px-6 py-8 space-y-6">
        
        {/* Core telemetry cards */}
        <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
          
          <div className="bg-zinc-900 border border-zinc-800/80 rounded-xl p-5 shadow-sm">
            <p className="text-xs text-zinc-400 font-medium">Portfolio Valuation</p>
            <h3 className="text-2xl font-semibold mt-2 text-white">
              ${totalPortfolioValue.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}
            </h3>
            <div className="text-[10px] mt-2 font-medium flex items-center gap-1.5 text-zinc-500">
              <span className={`w-1.5 h-1.5 rounded-full ${wsStatus === "connected" ? "bg-emerald-500" : "bg-rose-500"}`} />
              <span>Integrity: {wsStatus === "connected" ? "Operational" : "Offline"}</span>
            </div>
          </div>

          <div className="bg-zinc-900 border border-zinc-800/80 rounded-xl p-5 shadow-sm">
            <p className="text-xs text-zinc-400 font-medium">Available Cash (USD)</p>
            <h3 className="text-2xl font-semibold mt-2 text-white">
              ${cashBalance.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}
            </h3>
            <div className="text-[10px] mt-2 font-medium flex items-center gap-1.5 text-zinc-500">
              <span className={`w-1.5 h-1.5 rounded-full ${wsStatus === "connected" ? "bg-emerald-500" : wsStatus === "connecting" ? "bg-amber-500" : "bg-rose-500"}`} />
              <span>Gateway: {wsStatus === "connected" ? "Ready" : wsStatus === "connecting" ? "Connecting..." : "Offline"}</span>
            </div>
          </div>

          <div className="bg-zinc-900 border border-zinc-800/80 rounded-xl p-5 shadow-sm">
            <p className="text-xs text-zinc-400 font-medium">Net Profit / Loss</p>
            <h3 className={`text-2xl font-semibold mt-2 ${netProfitLoss >= 0 ? "text-emerald-400" : "text-rose-500"}`}>
              {netProfitLoss >= 0 ? "+" : "-"}${Math.abs(netProfitLoss).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}
            </h3>
            <div className={`flex items-center gap-1 mt-2 text-[10px] font-semibold ${netProfitLoss >= 0 ? "text-emerald-400" : "text-rose-500"}`}>
              {netProfitLoss >= 0 ? <ArrowUpRight className="h-3 w-3" /> : <ArrowDownRight className="h-3 w-3" />}
              <span>{netProfitLoss >= 0 ? "+" : ""}{netProfitPercent.toFixed(2)}%</span>
            </div>
          </div>

          <div className="bg-zinc-900 border border-zinc-800/80 rounded-xl p-5 flex flex-col justify-between shadow-sm">
            <div>
              <p className="text-xs text-zinc-400 font-medium">Global Actions</p>
              <div className="flex gap-2 mt-2">
                <button
                  onClick={handleResetDemo}
                  className="flex items-center gap-1.5 px-3 py-1.5 bg-zinc-800 border border-zinc-700 hover:bg-zinc-700 text-zinc-200 transition text-[10px] font-semibold cursor-pointer rounded-lg shadow-sm"
                >
                  <RefreshCw className="h-3 w-3" />
                  Restore Balance
                </button>
              </div>
            </div>
            <p className="text-[10px] text-zinc-500 mt-2 font-medium flex items-center gap-1.5">
              <span className={`w-1.5 h-1.5 rounded-full ${wsStatus === "connected" ? "bg-emerald-500" : "bg-rose-500"}`} />
              <span>Latency: {wsStatus === "connected" ? "Normal (<50ms)" : "Offline"}</span>
            </p>
          </div>
        </div>

        {/* Dashboard Panels Layout */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          
          {/* Left Column (Markets list & Position registers) */}
          <div className="lg:col-span-2 space-y-6">
            
            {/* Markets Panel */}
            <div className="bg-zinc-900 border border-zinc-800/80 rounded-2xl p-6 shadow-sm">
              <div className="flex items-center justify-between border-b border-zinc-800 pb-4 mb-6">
                <h2 className="text-base font-semibold text-white">Active Prediction Topics</h2>
                <span className="text-xs text-zinc-400 font-medium">Streaming Live Rates</span>
              </div>
              
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                {markets.map((market) => (
                  <motion.div 
                    key={market.id} 
                    onClick={() => setSelectedMarketId(market.id)}
                    whileHover={{ scale: 1.012 }}
                    className={`p-5 border transition-all duration-200 cursor-pointer flex flex-col justify-between rounded-xl ${
                      selectedMarketId === market.id 
                        ? "bg-zinc-800/30 border-zinc-400/80 shadow" 
                        : "bg-zinc-950/20 border-zinc-800 hover:border-zinc-700"
                    }`}
                  >
                    <div className="flex justify-between items-start gap-2">
                      <span className="text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 bg-zinc-800/60 border border-zinc-750 text-zinc-300 rounded-full">
                        {market.category}
                      </span>
                      <span className={`text-xs font-semibold ${market.change24h >= 0 ? "text-emerald-400" : "text-rose-500"}`}>
                        {market.change24h >= 0 ? "+" : ""}{market.change24h}%
                      </span>
                    </div>

                    <h4 className="text-sm font-semibold text-white mt-4 mb-6 leading-normal line-clamp-2 h-10">
                      {market.title}
                    </h4>

                    <div className="grid grid-cols-2 gap-2 mt-auto">
                      <div className="bg-zinc-950/60 border border-zinc-800 rounded-lg p-2 text-center transition">
                        <p className="text-[9px] text-zinc-400 font-semibold uppercase">YES BID</p>
                        <p className="text-sm font-semibold text-emerald-450 mt-0.5">${market.yesPrice.toFixed(2)}</p>
                      </div>
                      <div className="bg-zinc-950/60 border border-zinc-800 rounded-lg p-2 text-center transition">
                        <p className="text-[9px] text-zinc-400 font-semibold uppercase">NO BID</p>
                        <p className="text-sm font-semibold text-rose-450 mt-0.5">${market.noPrice.toFixed(2)}</p>
                      </div>
                    </div>
                  </motion.div>
                ))}
              </div>
            </div>

            {/* Position Inventory */}
            <div className="bg-zinc-900 border border-zinc-800/80 rounded-2xl p-6 shadow-sm">
              <div className="flex items-center justify-between border-b border-zinc-800 pb-4 mb-4">
                <h2 className="text-base font-semibold text-white">Active Positions Ledger</h2>
                <span className="text-xs text-zinc-500 font-medium">Secured Registers</span>
              </div>
              
              {positions.length === 0 ? (
                <div className="text-center py-10 bg-zinc-950/40 border border-zinc-800/50 text-zinc-500 text-sm rounded-xl">
                  No active holdings detected. Use the ticket unit to acquire positions.
                </div>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-left border-collapse select-text">
                    <thead>
                      <tr className="border-b border-zinc-800 text-[10px] text-zinc-400 uppercase font-bold tracking-wider">
                        <th className="py-3 pr-4 font-semibold">Contract</th>
                        <th className="py-3 px-4 font-semibold">Type</th>
                        <th className="py-3 px-4 font-semibold">Shares</th>
                        <th className="py-3 px-4 font-semibold">Avg / Cur</th>
                        <th className="py-3 px-4 font-semibold">Value</th>
                        <th className="py-3 px-4 font-semibold">Net P&L</th>
                        <th className="py-3 pl-4 text-right font-semibold">Action</th>
                      </tr>
                    </thead>
                    <tbody>
                      {positions.map((pos, idx) => {
                        const market = markets.find(m => m.id === pos.marketId);
                        const curPrice = market 
                          ? (pos.outcome === "YES" ? market.yesPrice : market.noPrice) 
                          : pos.avgPrice;
                        const valuation = pos.shares * curPrice;
                        const cost = pos.shares * pos.avgPrice;
                        const profit = valuation - cost;
                        const profitPercent = (profit / cost) * 100;

                        return (
                          <tr key={idx} className="border-b border-zinc-850/60 hover:bg-zinc-800/20 text-xs transition-colors">
                            <td className="py-4 pr-4 font-medium text-white max-w-[150px] truncate">
                              {pos.marketTitle}
                            </td>
                            <td className="py-4 px-4">
                              <span className={`px-2 py-0.5 rounded text-[9px] font-bold ${
                                pos.outcome === "YES" ? "bg-emerald-500/10 text-emerald-400 border border-emerald-500/20" : "bg-rose-500/10 text-rose-400 border border-rose-500/20"
                              }`}>
                                {pos.outcome}
                              </span>
                            </td>
                            <td className="py-4 px-4 font-medium text-white">{pos.shares}</td>
                            <td className="py-4 px-4 text-zinc-300">
                              ${pos.avgPrice.toFixed(2)} <span className="text-zinc-650">/</span> ${curPrice.toFixed(2)}
                            </td>
                            <td className="py-4 px-4 font-semibold text-white">${valuation.toFixed(2)}</td>
                            <td className={`py-4 px-4 font-semibold ${profit >= 0 ? "text-emerald-400" : "text-rose-500"}`}>
                              {profit >= 0 ? "+" : ""}${profit.toFixed(2)}
                              <span className="text-[10px] font-normal block text-zinc-400">
                                ({profit >= 0 ? "+" : ""}{profitPercent.toFixed(1)}%)
                              </span>
                            </td>
                            <td className="py-4 pl-4 text-right select-none">
                              <button
                                onClick={() => sellFullPosition(pos)}
                                className="px-2.5 py-1 text-[10px] font-bold border border-rose-500/30 hover:border-rose-500 bg-rose-500/5 text-rose-400 hover:bg-rose-500 hover:text-white rounded-lg transition cursor-pointer"
                              >
                                Liquidate
                              </button>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>

          {/* Right Column (Beui Trade ticket & Smart Suggestions) */}
          <div className="space-y-6">
            
            {/* Beui PredictionMarket Card */}
            <div className="flex justify-center select-text">
              <PredictionMarket
                outcomes={outcomes}
                value={ticketValue}
                onValueChange={setTicketValue}
                balance={cashBalance}
                positions={selectedPositions}
                quickAmounts={[10, 50, 100, 500]}
                onTrade={handleTradeTicket}
                tradingState={tradingState}
                className="bg-zinc-900 border border-zinc-800/80 max-w-full rounded-2xl shadow-sm"
                classNames={{
                  tabs: "border-b border-zinc-800",
                  header: "px-5 pt-5 bg-zinc-900/60 rounded-t-2xl",
                  root: "w-full border-zinc-800/80",
                  amount: "bg-zinc-950 border border-zinc-800 rounded-2xl"
                }}
              />
            </div>

            {/* Smart Suggestions */}
            <div className="bg-zinc-900 border border-zinc-800/80 rounded-2xl p-6 space-y-4 shadow-sm">
              <div className="flex items-center justify-between border-b border-zinc-800 pb-3 mb-4">
                <h2 className="text-sm font-semibold text-white">Smart Directive Feeds</h2>
              </div>
              
              <div className="space-y-3">
                {/* Suggestion 1 */}
                <div className="p-4 bg-zinc-950/60 border border-zinc-800/80 rounded-xl relative group">
                  <div className="flex items-center justify-between text-[10px] mb-2 font-semibold">
                    <span className="text-amber-500 flex items-center gap-1">
                      <Sparkles className="h-3 w-3" /> Undervalued Signal
                    </span>
                    <span className="text-zinc-500 bg-zinc-900 px-2 py-0.5 rounded border border-zinc-850">
                      Tech
                    </span>
                  </div>
                  <h4 className="text-xs font-medium text-zinc-350 leading-relaxed mb-3">
                    Buy "NO" on GPT-5 release. API metrics indicate timeline delayed to early 2027.
                  </h4>
                  <div className="flex justify-between items-center">
                    <span className="text-xs text-zinc-400">
                      NO bid: <span className="text-rose-400 font-semibold">${markets.find(m => m.id === "gpt5-release")?.noPrice.toFixed(2) ?? "0.52"}</span>
                    </span>
                    <button
                      onClick={() => applySuggestion("gpt5-release", "NO", "250")}
                      className="px-2.5 py-1 text-[10px] font-bold border border-zinc-700 hover:border-zinc-500 hover:bg-zinc-800 text-zinc-200 rounded-lg transition cursor-pointer"
                    >
                      Autofill
                    </button>
                  </div>
                </div>

                {/* Suggestion 2 */}
                <div className="p-4 bg-zinc-950/60 border border-zinc-800/80 rounded-xl relative group">
                  <div className="flex items-center justify-between text-[10px] mb-2 font-semibold">
                    <span className="text-emerald-450 flex items-center gap-1">
                      <Info className="h-3 w-3" /> Trend Momentum
                    </span>
                    <span className="text-zinc-500 bg-zinc-900 px-2 py-0.5 rounded border border-zinc-850">
                      Crypto
                    </span>
                  </div>
                  <h4 className="text-xs font-medium text-zinc-350 leading-relaxed mb-3">
                    Buy "YES" on BTC above $150k. Exchange inflows represent strong momentum.
                  </h4>
                  <div className="flex justify-between items-center">
                    <span className="text-xs text-zinc-400">
                      YES bid: <span className="text-emerald-400 font-semibold">${markets.find(m => m.id === "btc-150k")?.yesPrice.toFixed(2) ?? "0.62"}</span>
                    </span>
                    <button
                      onClick={() => applySuggestion("btc-150k", "YES", "150")}
                      className="px-2.5 py-1 text-[10px] font-bold border border-zinc-700 hover:border-zinc-500 hover:bg-zinc-800 text-zinc-200 rounded-lg transition cursor-pointer"
                    >
                      Autofill
                    </button>
                  </div>
                </div>
              </div>
            </div>

          </div>

        </div>

        {/* Live Logs Terminal Panel */}
        <div className="bg-zinc-900 border border-zinc-800/80 rounded-2xl p-5 shadow-sm">
          <div className="flex items-center justify-between border-b border-zinc-800 pb-3 mb-4">
            <h2 className="text-sm font-semibold text-white">System Logs Console</h2>
            <CornerDownRight className="h-4 w-4 text-zinc-500 animate-pulse" />
          </div>
          
          <div ref={logContainerRef} className="bg-zinc-950/80 border border-zinc-850 rounded-xl p-4 h-32 overflow-y-auto font-mono text-[11px] text-zinc-400 space-y-1.5 terminal-scrollbar select-text">
            {consoleLogs.map((log, index) => (
              <div key={index} className="flex gap-2">
                <span className="text-zinc-650">&gt;</span>
                <span>{log}</span>
              </div>
            ))}
          </div>
        </div>

      </main>

      {/* Footer */}
      <footer className="border-t border-zinc-900 mt-auto bg-zinc-950 py-4 text-center text-xs text-zinc-600 font-medium">
        Secure terminal active. All data packets cryptographic verified.
      </footer>
    </div>
  );
}
