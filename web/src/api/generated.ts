// Generated from api/openapi.json. Do not edit by hand.

export interface APIError {
  "code": string;
  "details"?: unknown;
  "message": string;
  "request_id"?: string;
}

export interface AgentStreamError {
  "code": string;
  "message": string;
  "request_id"?: string;
  "type": "error";
}

export interface ErrorEnvelope {
  "error": APIError;
}

export interface Finance {
  "GuDongRenShu"?: number;
  "JingLiRun"?: number;
  "JingZiChan"?: number;
  "LiuTongGuBen"?: number;
  "MeiGuJingZiChan"?: number;
  "ZhuYingShouRu"?: number;
  "ZongGuBen"?: number;
  "ZongZiChan"?: number;
}

export interface Kline {
  "Amount": number;
  "Close": number;
  "High": number;
  "Low": number;
  "Open": number;
  "Time": string;
  "Volume": number;
}

export interface Quote {
  "Amount"?: number;
  "Code": string;
  "High"?: number;
  "LastClose"?: number;
  "Low"?: number;
  "Name"?: string;
  "Open"?: number;
  "Price": number;
  "Volume"?: number;
}

export interface StockRef {
  "code"?: string;
  "match_type"?: string;
  "confidence"?: number;
}

export interface NewsSummary {
  "id"?: string;
  "source"?: string;
  "newsType"?: string;
  "title"?: string;
  "summary"?: string;
  "publishTime"?: string;
  "hotScore"?: number;
  "tags"?: string[];
  "stockRefs"?: StockRef[];
  "relatedStocks"?: string[];
  "url"?: string;
}

export interface HotTopicHeadline {
  "newsId"?: string;
  "title"?: string;
  "summary"?: string;
  "source"?: string;
  "publishTime"?: string;
  "url"?: string;
  "matchReason"?: string;
}

export interface HotTopicStock {
  "code"?: string;
  "name"?: string;
  "mentions"?: number;
  "titleHits"?: number;
  "nativeHits"?: number;
  "avgHotScore"?: number;
  "sources"?: string[];
  "hotScore"?: number;
  "headlines"?: HotTopicHeadline[];
}

export interface HotTopicResult {
  "date"?: string;
  "tradingDate"?: string;
  "fallback"?: boolean;
  "status"?: string;
  "items"?: HotTopicStock[];
  "asOf"?: string;
  "syncedCount"?: number;
  "degraded"?: SourceDegradation[];
  "message"?: string;
}

export interface SourceDegradation {
  "source"?: string;
  "error"?: string;
}

export interface StockNewsResult {
  "code"?: string;
  "status"?: string;
  "items"?: NewsSummary[];
  "asOf"?: string;
  "degraded"?: SourceDegradation[];
  "message"?: string;
  "weakCount"?: number;
}

export interface StateFilter {
  "conditions"?: Record<string, unknown>[];
  "transition"?: Record<string, unknown>;
}

export interface ForwardObservation {
  "contract": ForwardObservationContract;
  "evaluation"?: ForwardObservationEvaluation;
}

export interface ForwardObservationList {
  "items": ForwardObservation[];
  "total": number;
  "summary": Record<string, unknown>;
}

export interface ObservationMethodSummary {
  "total": number;
  "concluded_complete": number;
  "hit_complete": number;
}

export interface ForwardObservationCreate {
  "selection_run_id": string;
  "code": string;
  "method_id"?: string;
}

export interface ForwardObservationRefresh {
  "id"?: string;
}

export interface ForwardObservationRefreshResult {
  "running": boolean;
  "started": boolean;
}

export interface ForwardObservationContract {
  "id": string;
  "selection_run_id"?: string;
  "code": string;
  "name"?: string;
  "method_id": string;
  "method_version_id": string;
  "method_name"?: string;
  "signal_date": string;
  "baseline": number;
  "baseline_kind"?: string;
  "snapshot_id"?: string;
  "feature_snapshot_id"?: string;
  "feature_hash"?: string;
  "snapshot_adjustment"?: string;
  "outcome": Record<string, unknown>;
  "rules"?: Record<string, unknown>;
  "evidence"?: Record<string, unknown>;
  "created_at"?: string;
  "contract_hash": string;
}

export interface ForwardObservationEvaluation {
  "evaluation_version"?: string;
  "status": string;
  "reason"?: string;
  "as_of": string;
  "data_as_of"?: string;
  "progress": number;
  "horizon": number;
  "target"?: number;
  "hit_date"?: string;
  "deadline"?: string;
  "latest_close"?: number;
  "return_pct"?: number;
  "complete": boolean;
  "missing_dates"?: string[];
  "data_hash": string;
  "evaluated_at": string;
  "bars"?: Record<string, unknown>[];
}

export const operations = {
  postApiAgentChat: { method: "POST", path: "/api/agent/chat" },
  postApiAgentResearch: { method: "POST", path: "/api/agent/research" },
  getApiAgentChatSessionList: { method: "GET", path: "/api/agent/chat/session/list" },
  postApiAgentChatSessionSave: { method: "POST", path: "/api/agent/chat/session/save" },
  getApiAgentChatSessionId: { method: "GET", path: "/api/agent/chat/session/{id}" },
  streamAgentChat: { method: "POST", path: "/api/agent/chat/stream" },
  postApiAgentDebate: { method: "POST", path: "/api/agent/debate" },
  getApiAgentDiagnose: { method: "GET", path: "/api/agent/diagnose" },
  getApiAgentSessions: { method: "GET", path: "/api/agent/sessions" },
  getApiAgentState: { method: "GET", path: "/api/agent/state" },
  getApiAgentTranscript: { method: "GET", path: "/api/agent/transcript" },
  getApiAuction: { method: "GET", path: "/api/auction" },
  getApiBlock: { method: "GET", path: "/api/block" },
  getApiBlockFiles: { method: "GET", path: "/api/block/files" },
  getApiBlockList: { method: "GET", path: "/api/block/list" },
  getApiBlockShow: { method: "GET", path: "/api/block/show" },
  getApiCodes: { method: "GET", path: "/api/codes" },
  getApiCodesList: { method: "GET", path: "/api/codes/list" },
  getApiCodesMarket: { method: "GET", path: "/api/codes/market" },
  getApiCodesMarketcap: { method: "GET", path: "/api/codes/marketcap" },
  getApiCodesStats: { method: "GET", path: "/api/codes/stats" },
  getApiCompany: { method: "GET", path: "/api/company" },
  getApiCompanyContent: { method: "GET", path: "/api/company/content" },
  getApiCount: { method: "GET", path: "/api/count" },
  getFinance: { method: "GET", path: "/api/finance" },
  getApiFinanceMetrics: { method: "GET", path: "/api/finance/metrics" },
  getApiFinanceTrends: { method: "GET", path: "/api/finance/trends" },
  getApiHistory: { method: "GET", path: "/api/history" },
  postApiHistory: { method: "POST", path: "/api/history" },
  deleteApiHistoryCode: { method: "DELETE", path: "/api/history/{code}" },
  getApiIndex: { method: "GET", path: "/api/index" },
  getApiIndicator: { method: "GET", path: "/api/indicator" },
  getKline: { method: "GET", path: "/api/kline" },
  postApiKlineClean: { method: "POST", path: "/api/kline/clean" },
  getApiMinute: { method: "GET", path: "/api/minute" },
  getApiNewsAlerts: { method: "GET", path: "/api/news/alerts" },
  getApiNewsAlertsCount: { method: "GET", path: "/api/news/alerts/count" },
  putApiNewsAlertsReadAll: { method: "PUT", path: "/api/news/alerts/read-all" },
  postApiNewsAlertsRule: { method: "POST", path: "/api/news/alerts/rule" },
  deleteApiNewsAlertsRuleId: { method: "DELETE", path: "/api/news/alerts/rule/{id}" },
  putApiNewsAlertsRuleId: { method: "PUT", path: "/api/news/alerts/rule/{id}" },
  getApiNewsAlertsRules: { method: "GET", path: "/api/news/alerts/rules" },
  getApiNewsAlertsUnread: { method: "GET", path: "/api/news/alerts/unread" },
  postApiNewsAlertsWatchlist: { method: "POST", path: "/api/news/alerts/watchlist" },
  putApiNewsAlertsIdRead: { method: "PUT", path: "/api/news/alerts/{id}/read" },
  getApiNewsEvents: { method: "GET", path: "/api/news/events" },
  postApiNewsEventsRefresh: { method: "POST", path: "/api/news/events/refresh" },
  getApiNewsEventsId: { method: "GET", path: "/api/news/events/{id}" },
  getApiNewsFeed: { method: "GET", path: "/api/news/feed" },
  getApiNewsFeedSources: { method: "GET", path: "/api/news/feed/sources" },
  getApiNewsFeedFacets: { method: "GET", path: "/api/news/feed/facets" },
  postApiNewsFetch: { method: "POST", path: "/api/news/fetch" },
  postApiNewsFetchBrowser: { method: "POST", path: "/api/news/fetch/browser" },
  getApiNewsItemId: { method: "GET", path: "/api/news/item/{id}" },
  getApiNewsSearch: { method: "GET", path: "/api/news/search" },
  getApiNewsSentimentHeatmap: { method: "GET", path: "/api/news/sentiment/heatmap" },
  getApiNewsSentimentMarket: { method: "GET", path: "/api/news/sentiment/market" },
  getApiNewsSentimentStockCode: { method: "GET", path: "/api/news/sentiment/stock/{code}" },
  getApiNewsSentimentTrend: { method: "GET", path: "/api/news/sentiment/trend" },
  getApiNewsTopics: { method: "GET", path: "/api/news/topics" },
  getApiNewsStockCode: { method: "GET", path: "/api/news/stock/{code}" },
  getApiParadigmAlerts: { method: "GET", path: "/api/paradigm/alerts" },
  postApiParadigmAnalyze: { method: "POST", path: "/api/paradigm/analyze" },
  postApiParadigmBacktest: { method: "POST", path: "/api/paradigm/backtest" },
  postApiParadigmEvaluate: { method: "POST", path: "/api/paradigm/evaluate" },
  getApiParadigmList: { method: "GET", path: "/api/paradigm/list" },
  getApiParadigmStats: { method: "GET", path: "/api/paradigm/stats" },
  getApiParadigmStockCode: { method: "GET", path: "/api/paradigm/stock/{code}" },
  deleteApiParadigmId: { method: "DELETE", path: "/api/paradigm/{id}" },
  putApiParadigmIdReview: { method: "PUT", path: "/api/paradigm/{id}/review" },
  getQuote: { method: "GET", path: "/api/quote" },
  getApiQuotes: { method: "GET", path: "/api/quotes" },
  getApiScreen: { method: "GET", path: "/api/screen" },
  getApiSettingsIndicator: { method: "GET", path: "/api/settings/indicator" },
  putApiSettingsIndicator: { method: "PUT", path: "/api/settings/indicator" },
  getApiSignalAnalysis: { method: "GET", path: "/api/signal-analysis" },
  getApiStockCompare: { method: "GET", path: "/api/stock/compare" },
  getApiStockStateSeries: { method: "GET", path: "/api/stock/{code}/state-series" },
  getApiStockinfo: { method: "GET", path: "/api/stockinfo" },
  getApiStockinfoCount: { method: "GET", path: "/api/stockinfo/count" },
  postApiStockinfoSync: { method: "POST", path: "/api/stockinfo/sync" },
  getApiStockinfoCode: { method: "GET", path: "/api/stockinfo/{code}" },
  getApiStockpool: { method: "GET", path: "/api/stockpool" },
  postApiStockpool: { method: "POST", path: "/api/stockpool" },
  deleteApiStockpoolId: { method: "DELETE", path: "/api/stockpool/{id}" },
  getApiStocksSearch: { method: "GET", path: "/api/stocks/search" },
  getApiStocksSearchIndex: { method: "GET", path: "/api/stocks/search-index" },
  postApiSyncDaily: { method: "POST", path: "/api/sync/daily" },
  getApiSyncFreshness: { method: "GET", path: "/api/sync/freshness" },
  getApiSyncState: { method: "GET", path: "/api/sync/state" },
  getApiTrade: { method: "GET", path: "/api/trade" },
  getApiTrades: { method: "GET", path: "/api/trades" },
  postApiTrades: { method: "POST", path: "/api/trades" },
  getApiTradesPositions: { method: "GET", path: "/api/trades/positions" },
  deleteApiTradesId: { method: "DELETE", path: "/api/trades/{id}" },
  getApiWatchlist: { method: "GET", path: "/api/watchlist" },
  postApiWatchlist: { method: "POST", path: "/api/watchlist" },
  getApiWatchlistGroups: { method: "GET", path: "/api/watchlist/groups" },
  deleteApiWatchlistGroup: { method: "DELETE", path: "/api/watchlist/group" },
  deleteApiWatchlistCode: { method: "DELETE", path: "/api/watchlist/{code}" },
  putApiWatchlistCodeGroup: { method: "PUT", path: "/api/watchlist/{code}/group" },
  putApiWatchlistCodeNote: { method: "PUT", path: "/api/watchlist/{code}/note" },
  getApiXdxr: { method: "GET", path: "/api/xdxr" },
  getHealth: { method: "GET", path: "/health" },
  getDataSyncDiagnostics: { method: "GET", path: "/health/data-sync" },
  getDiagnostics: { method: "GET", path: "/health/diagnostics" },
  getLiveness: { method: "GET", path: "/health/live" },
  getReadiness: { method: "GET", path: "/health/ready" },
  getApiForwardRuns: { method: "GET", path: "/api/forward/runs" },
  postApiForwardRuns: { method: "POST", path: "/api/forward/runs" },
  getApiForwardRunsId: { method: "GET", path: "/api/forward/runs/{id}" },
  getApiForwardRunsIdSignals: { method: "GET", path: "/api/forward/runs/{id}/signals" },
  getApiForwardRunsIdEquity: { method: "GET", path: "/api/forward/runs/{id}/equity" },
  getApiForwardRunsIdCompare: { method: "GET", path: "/api/forward/runs/{id}/compare" },
  postApiForwardRunsIdExecute: { method: "POST", path: "/api/forward/runs/{id}/execute" },
  postApiForwardRunsIdFinalize: { method: "POST", path: "/api/forward/runs/{id}/finalize" },
  getApiForwardSignals: { method: "GET", path: "/api/forward/signals" },
  getApiForwardSignalsId: { method: "GET", path: "/api/forward/signals/{id}" },
  getApiMethods: { method: "GET", path: "/api/methods" },
  getApiMethodsId: { method: "GET", path: "/api/methods/{id}" },
  deleteApiMethodsId: { method: "DELETE", path: "/api/methods/{id}" },
  getApiMethodsIdAudit: { method: "GET", path: "/api/methods/{id}/audit" },
  getApiMethodFamiliesId: { method: "GET", path: "/api/method-families/{id}" },
  getApiMonitoringReport: { method: "GET", path: "/api/monitoring/report" },
  postApiMonitoringReportRefresh: { method: "POST", path: "/api/monitoring/report/refresh" },
  getApiMonitoringAlerts: { method: "GET", path: "/api/monitoring/alerts" },
  getApiMonitoringConfig: { method: "GET", path: "/api/monitoring/config" },
  postApiAutomationRun: { method: "POST", path: "/api/automation/run" },
  getApiAutomationJobs: { method: "GET", path: "/api/automation/jobs" },
  getApiAutomationOutbox: { method: "GET", path: "/api/automation/outbox" },
  postApiDiscoverRun: { method: "POST", path: "/api/discover/run" },
  getApiDiscoverTraces: { method: "GET", path: "/api/discover/traces" },
  postApiPositionDecisionsRun: { method: "POST", path: "/api/position-decisions/run" },
  getApiPositionDecisionsToday: { method: "GET", path: "/api/position-decisions/today" },
  getApiPositionDecisionRun: { method: "GET", path: "/api/position-decisions/runs/{id}" },
  getApiSelectionsToday: { method: "GET", path: "/api/selections/today" },
  getApiSelectionRuns: { method: "GET", path: "/api/selections/runs" },
  getApiSelectionRun: { method: "GET", path: "/api/selections/runs/{id}" },
  getApiMonitoringHealth: { method: "GET", path: "/api/monitoring/health" },
  postApiMonitoringAlertsIdAck: { method: "POST", path: "/api/monitoring/alerts/{id}/ack" },
  postApiMonitoringAlertsIdResolve: { method: "POST", path: "/api/monitoring/alerts/{id}/resolve" },
  getApiDashboardToday: { method: "GET", path: "/api/dashboard/today" },
  postApiOnboardingRun: { method: "POST", path: "/api/onboarding/run" },
  postApiMethodsSeed: { method: "POST", path: "/api/methods/seed" },
  postApiMethodsResearchRun: { method: "POST", path: "/api/methods/research/run" },
  getApiMethodsResearchLast: { method: "GET", path: "/api/methods/research/last" },
  getApiMethodsResearchStatus: { method: "GET", path: "/api/methods/research/status" },
  getApiMethodsRejectStats: { method: "GET", path: "/api/methods/reject-stats" },
  getApiMethodsForwardHealth: { method: "GET", path: "/api/methods/forward-health" },
  postApiMethodsFeedback: { method: "POST", path: "/api/methods/{id}/feedback" },
  postApiSelectionsRun: { method: "POST", path: "/api/selections/run" },
  postApiFactorsResearchRun: { method: "POST", path: "/api/factors/research/run" },
  getApiFactorsResearchLast: { method: "GET", path: "/api/factors/research/last" },
  getApiFactorsPicksLast: { method: "GET", path: "/api/factors/picks/last" },
  postApiParadigmIdPromote: { method: "POST", path: "/api/paradigm/{id}/promote" },
  getApiParadigmIdPromotionStatus: { method: "GET", path: "/api/paradigm/{id}/promotion/status" },
  getApiParadigmIdEvidence: { method: "GET", path: "/api/paradigm/{id}/evidence" },
  getApiMethodsResearchTracesSummary: { method: "GET", path: "/api/methods/research/traces/{id}/summary" },
  getApiMethodsIdPool: { method: "GET", path: "/api/methods/{id}/pool" },
  getApiStates: { method: "GET", path: "/api/states" },
  getApiStatesSeries: { method: "GET", path: "/api/states/series" },
  getApiStatesCompare: { method: "GET", path: "/api/states/compare" },
  getApiScreenOptions: { method: "GET", path: "/api/screen/options" },
  getApiForwardObservations: { method: "GET", path: "/api/forward/observations" },
  postApiForwardObservations: { method: "POST", path: "/api/forward/observations" },
  getApiForwardObservationsMethodSummary: { method: "GET", path: "/api/forward/observations/method-summary" },
  postApiForwardObservationsRefresh: { method: "POST", path: "/api/forward/observations/refresh" },
  getApiForwardObservationsId: { method: "GET", path: "/api/forward/observations/{id}" },
} as const;
