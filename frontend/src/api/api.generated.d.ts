// Generated from App (app.go) by `make api`. Do not edit.
// The backend's methods and the shapes they take and return.

export interface AgentModelInfo {
  id: string;
  label: string;
  note?: string;
  tier?: string;
  alias?: boolean;
}

export interface AgentStatus {
  name: string;
  label: string;
  available: boolean;
  path?: string;
  version?: string;
  problem?: string;
  billing: string;
}

export interface AgentWebAccess {
  mode: string;
  sites: (string)[];
}

export interface ApphomeMoved {
  at: string;
  backups: Record<string, string>;
}

export interface ApphomeRequest {
  by: string;
  at: string;
  key?: string;
}

export interface BrowserProvider {
  id: string;
  name: string;
  hosts: (string)[];
  hint?: string;
}

export interface BrowserSignInRecord {
  domain: string;
  at: string;
  ok: boolean;
  problem?: string;
  error?: string;
}

export interface BrowserState {
  domains: (string)[];
  signInHosts: (string)[];
  providers: (BrowserProvider)[];
  chrome: string;
  signInOpen: boolean;
  session: boolean;
  signIns: (BrowserSignInRecord)[];
  checking?: string;
}

export interface BuiltinAnswer {
  id: string;
  selected: (string)[];
  other?: string;
}

export interface BuiltinDeckStyle {
  name: string;
  about: string;
  colors: Record<string, string>;
  display: string;
  body: string;
  chart?: (string)[];
  chart_deep?: (string)[];
  faces?: (string)[];
  web_fonts?: string;
  custom?: boolean;
}

export interface BuiltinQuestion {
  id: string;
  question: string;
  options: (string)[];
  multiple?: boolean;
  recommended?: (string)[];
  allowOther?: boolean;
  why?: string;
  optional?: boolean;
  default?: string;
}

export interface BusEvent {
  seq: number;
  ts: string;
  run_id?: string;
  step?: string;
  type: string;
  summary?: string;
}

export interface ChatColumn {
  name: string;
  type: string;
}

export interface ChatData {
  name: string;
  step?: string;
  title?: string;
  setup?: boolean;
  bytes: number;
  at: string;
}

export interface ChatEntry {
  name: string;
  title: string;
  kind: string;
  table?: string;
  columns?: (ChatColumn)[];
  rows?: number;
  passages?: number;
  bytes: number;
}

export interface ChatMemoryUsed {
  preferences: number;
  guessed: number;
  summaries: number;
  actions: number;
  at: string;
}

export interface ChatMessage {
  id: string;
  role: string;
  text: string;
  at: string;
  steps?: (ChatStepRun)[];
  files?: (string)[];
  error?: string;
  followups?: (string)[];
  remember?: (ChatRememberItem)[];
  recipe?: string;
  usage?: ChatUsage | null;
  agent?: string;
  model?: string;
}

export interface ChatPassage {
  name: string;
  title: string;
  heading?: string;
  text: string;
  kind?: string;
  type?: string;
}

export interface ChatRememberItem {
  id: string;
  text: string;
  clashId?: string;
  clashText?: string;
}

export interface ChatSession {
  id: string;
  flow: string;
  flowName: string;
  title: string;
  created: string;
  updated: string;
  status: string;
  error?: string;
  inputs?: Record<string, string>;
  setupAt?: string;
  setupRun?: string;
  agent?: string;
  model?: string;
  agentSession?: string;
  costUsd?: number;
  tokens?: number;
  usage?: ChatUsage;
  setupUsage?: ChatUsage;
  agentSoFar?: ChatUsage;
  messages: number;
  data?: (ChatData)[];
  archived?: boolean;
  refreshed?: boolean;
  connectors?: (string)[];
  connectorsNew?: boolean;
  skills?: (ChatSkill)[];
  skillsNew?: boolean;
  memoryUsed?: ChatMemoryUsed | null;
}

export interface ChatSkill {
  path: string;
  name?: string;
  mode?: string;
  version?: string;
}

export interface ChatStepRun {
  tool: string;
  title: string;
  args?: Record<string, unknown>;
  data?: string;
  durationMs: number;
  error?: string;
  files?: (string)[];
  usage?: ChatUsage | null;
  run?: string;
}

export interface ChatUsage {
  prompts?: number;
  modelCalls?: number;
  premiumRequests?: number;
  inputTokens?: number;
  outputTokens?: number;
  cachedTokens?: number;
  costUsd?: number;
  toolRuns?: number;
  dataRuns?: number;
  recipes?: number;
  toolErrors?: number;
  agentTools?: number;
  durationMs?: number;
}

export interface CoreAdminStatus {
  hasKey: boolean;
  keyId?: string;
  name?: string;
  publicKey?: string;
  unlocked: boolean;
  keyTrusted: boolean;
  trusted: (CoreTrustedAdmin)[];
  policyPath: string;
  policyFound: boolean;
  policyError?: string;
  allowLocal: boolean;
  managedFile: string;
  machineCatalog: string;
}

export interface CoreAgentModels {
  agent: string;
  current: string;
  models: (AgentModelInfo)[];
}

export interface CoreAgentTool {
  name: string;
  title: string;
  group: string;
  desc: string;
  app?: boolean;
  readOnly?: boolean;
}

export interface CoreAlertRef {
  dashboard: string;
  dashboardName: string;
  alert: string;
  name: string;
  severity: string;
}

export interface CoreAlertView {
  alert: DashboardAlert;
  tileTitle: string;
  state: DashboardAlertState;
  snoozed?: boolean;
}

export interface CoreArchiveResult {
  path: string;
  tools: (string)[];
  moved: (string)[];
}

export interface CoreArgsHint {
  inputs: Record<string, string>;
  label: string;
  uses: number;
}

export interface CoreAttachment {
  path: string;
  name: string;
  size: number;
  mime: string;
  kind: string;
}

export interface CoreAuditQuery {
  allProjects?: boolean;
  since?: string;
  kind?: string;
  text?: string;
  limit?: number;
}

export interface CoreAuditView {
  entries: (StoreAuditEntry)[];
  total: number;
  intact: boolean;
  problem?: string;
}

export interface CoreBaseline {
  path: string;
  exists: boolean;
  commit?: string;
  current: boolean;
  requirements: number;
  kb?: string;
}

export interface CoreBrowserTest {
  ok: boolean;
  url: string;
  title?: string;
  chars: number;
  preview?: string;
  ms: number;
  problem?: string;
  host?: string;
  error?: string;
}

export interface CoreBuildCheck {
  project: string;
  stacks: (CoreBuildStack)[];
  tools: (CoreBuildTool)[];
  commands: (CoreCheckCommand)[];
  edited?: boolean;
  ready: boolean;
  running?: string;
  last?: CoreBuildRun | null;
  skip?: CoreBuildSkip | null;
  os: string;
}

export interface CoreBuildResult {
  ok: boolean;
  command: string;
  output: string;
}

export interface CoreBuildRun {
  at: string;
  by?: string;
  results: (CoreCheckResult)[];
  ok: boolean;
}

export interface CoreBuildSkip {
  at: string;
  by: string;
  why: string;
}

export interface CoreBuildStack {
  id: string;
  name: string;
  file: string;
}

export interface CoreBuildTool {
  id: string;
  name: string;
  for: string;
  need?: string;
  needWhy?: string;
  found: boolean;
  version?: string;
  ok: boolean;
  problem?: string;
  install?: (CoreInstallStep)[];
  link?: string;
}

export interface CoreBuiltinTool {
  name: string;
  title: string;
  description: string;
  inputSchema: Record<string, unknown>;
  readOnly: boolean;
  group: string;
  app?: boolean;
  enabled: boolean;
}

export interface CoreChangedFile {
  path: string;
  from?: string;
  status: string;
  added: number;
  removed: number;
  binary?: boolean;
  before?: boolean;
}

export interface CoreChatMemoryHints {
  args: (CoreArgsHint)[];
  questions: (string)[];
  open: (CoreOpenHint)[];
}

export interface CoreChatMemorySettings {
  aiSummaries: boolean;
}

export interface CoreChatflowInfo {
  id: string;
  name: string;
  desc?: string;
  inputs: (FlowInput)[];
  starters?: (string)[];
  setup: (string)[];
  tools: (FlowChatTool)[];
  vars?: (string)[];
  secrets?: (string)[];
  issues?: (string)[];
  asks?: (string)[];
  costLimit?: number;
  instructions?: string;
  skills?: (FlowSkill)[];
  model?: string;
}

export interface CoreCheckCommand {
  id: string;
  label: string;
  command: string;
}

export interface CoreCheckResult {
  id: string;
  command: string;
  exit: number;
  seconds: number;
  output: string;
  ok: boolean;
}

export interface CoreCodeChanges {
  git: boolean;
  from: string;
  since: string;
  commit?: string;
  files: (CoreChangedFile)[];
  note?: string;
}

export interface CoreCodeMap {
  path: string;
  exists: boolean;
  commit?: string;
  current: boolean;
  modules: (CoreCodeModule)[];
  units: (CoreCodeUnit)[];
  coverage?: string;
  glossary: (CoreGlossaryTerm)[];
  problems: (CoreMapProblem)[];
}

export interface CoreCodeModule {
  name: string;
  path?: string;
  purpose?: string;
  doc?: string;
  units: number;
}

export interface CoreCodeUnit {
  id: string;
  kind?: string;
  module?: string;
  file?: string;
  line?: number;
  summary?: string;
  doc?: string;
  docLine?: number;
  requirements?: (string)[];
  tests?: (string)[];
}

export interface CoreCondensePlan {
  documents: number;
  parts: number;
  split: number;
  toDo: number;
  calls: number;
  tables: number;
  parallel: number;
  model?: string;
  edited?: number;
}

export interface CoreCondenseState {
  kb: string;
  running: boolean;
  done: number;
  total: number;
  doing?: string;
  started?: string;
  finished?: string;
  docs: (CoreCondensedDoc)[];
  summary?: string;
  tables?: (string)[];
  error?: string;
  usage: StoreUsage;
  conversation?: string;
  run?: string;
  calls: number;
  callsPlan: number;
  oldFormat?: number;
}

export interface CoreCondensedDoc {
  name: string;
  title: string;
  file: string;
  stamp: string;
  bytes: number;
  size: number;
  missing?: (string)[];
  error?: string;
  at: string;
  doc?: string;
  part?: number;
  review?: string;
  format?: number;
  edited?: string;
  changed?: boolean;
  source?: string;
  entry?: string;
}

export interface CoreCondensedDocument {
  name: string;
  title: string;
  file: string;
  stamp: string;
  bytes: number;
  size: number;
  missing?: (string)[];
  error?: string;
  at: string;
  doc?: string;
  part?: number;
  review?: string;
  format?: number;
  edited?: string;
  changed?: boolean;
  source?: string;
  entry?: string;
  markdown: string;
  original: string;
}

export interface CoreConfluencePageDoc {
  id: string;
  title: string;
  parent?: string;
  kind: string;
  type: string;
  domain?: string;
  purpose?: string;
  keywords?: (string)[];
  implements?: (string)[];
  owner?: string;
  sources?: (string)[];
  stamp?: string;
  file?: string;
  missing?: (string)[];
  error?: string;
  markdown: string;
  storage: string;
}

export interface CoreConfluencePlan {
  source: string;
  business: number;
  technical: number;
  oldFormat?: number;
  pages: number;
  model?: string;
}

export interface CoreConfluenceState {
  kb: string;
  kinds: (string)[];
  running: boolean;
  done: number;
  total: number;
  doing?: string;
  started?: string;
  finished?: string;
  error?: string;
  source?: string;
  sections: number;
  tree: KbpagesTree;
  unplaced?: number;
  usage: StoreUsage;
  conversation?: string;
  run?: string;
  calls: number;
  callsPlan: number;
  planned?: (string)[];
  stale?: number;
  replan?: boolean;
  exported?: string;
  exportedAt?: string;
}

export interface CoreConnector {
  id: string;
  name: string;
  desc?: string;
  tool: string;
  fixed: Record<string, string>;
  dynamic: (string)[];
  updated?: string;
}

export interface CoreConnectorCheck {
  id: string;
  name: string;
  ready: boolean;
  note?: string;
}

export interface CoreConnectorCredential {
  name: string;
  source: string;
  env: string;
  envSet: boolean;
  via: string;
  optional?: boolean;
  own?: boolean;
}

export interface CoreConnectorData {
  path: string;
  kind: string;
  bytes: number;
  preview: string;
}

export interface CoreCopilotLoadResult {
  path: string;
  log: (string)[];
  tools: (string)[];
  note?: string;
}

export interface CoreCredentialSource {
  id: string;
  provider: string;
  label: string;
  where: string;
  found: boolean;
  who?: string;
  warn?: string;
}

export interface CoreDashRunFlow {
  id: string;
  name: string;
  aiSteps: number;
  skip?: string;
  inputs?: (CoreDashRunInput)[];
}

export interface CoreDashRunFlowView {
  flow: string;
  name: string;
  run: string;
  status: string;
  error?: string;
}

export interface CoreDashRunInput {
  name: string;
  label: string;
  type: string;
  value: string;
  options?: (string)[];
  required?: boolean;
  locked?: boolean;
}

export interface CoreDashRunPlan {
  flows: (CoreDashRunFlow)[];
  unit: string;
  low: number;
  high: number;
  basis?: string;
  say: string;
}

export interface CoreDashRunStarted {
  id: string;
  runs: (string)[];
}

export interface CoreDashRunView {
  id: string;
  at: string;
  why: string;
  page?: string;
  tile?: string;
  status: string;
  flows: (CoreDashRunFlowView)[];
}

export interface CoreDashSchedule {
  describe: string;
  nextRun?: string;
  lastRun?: string;
  lastError?: string;
  runs: number;
  missed: number;
  upcoming: (string)[];
}

export interface CoreDashboardCSS {
  css: string;
  removed?: (string)[];
  files: (string)[];
  classes: ((string)[])[];
}

export interface CoreDashboardDraft {
  dashboard: DashboardDashboard | null;
  notes?: (string)[];
  usage: StoreUsage;
}

export interface CoreDashboardLook {
  style?: string;
  css?: string;
  problem?: string;
}

export interface CoreDashboardView {
  dashboard: DashboardDashboard | null;
  page: DashboardPageView;
  read: string;
  summary?: string;
  schedule?: CoreDashSchedule | null;
  look: CoreDashboardLook;
  filters: (DashboardFilterView)[];
}

export interface CoreDatasetInfo {
  flow: string;
  flowName: string;
  name: string;
  label?: string;
  step: string;
  stepTitle: string;
  format: string;
  at?: string;
  rows?: number;
  columns?: (string)[];
  numbers?: (string)[];
  value?: string;
}

export interface CoreDesignRequest {
  prompt: string;
  flowId?: string;
  options?: number;
  model?: string;
}

export interface CoreDesignResult {
  options: (CoreFlowOption)[];
  usage: StoreUsage;
  repaired?: boolean;
  notes?: (string)[];
}

export interface CoreDiffRow {
  op: string;
  left?: string;
  right?: string;
  l?: number;
  r?: number;
}

export interface CoreEstimate {
  step?: string;
  title?: string;
  unit: string;
  low: number;
  high: number;
  model?: string;
  runs?: (string)[];
  basis?: string;
}

export interface CoreExtImportItem {
  name: string;
  desc?: string;
  tools?: (string)[];
  files: (string)[];
  entry?: string;
  exists: boolean;
}

export interface CoreFeedbackApplied {
  kind: string;
  target: string;
  name: string;
  file: string;
  version?: string;
}

export interface CoreFeedbackProposal {
  kind: string;
  target: string;
  targetName: string;
  new?: boolean;
  title: string;
  text: string;
  why?: string;
  question?: string;
}

export interface CoreFeedbackProposals {
  proposals: (CoreFeedbackProposal)[];
  note?: string;
  usage: StoreUsage;
}

export interface CoreFeedbackRequest {
  rating: string;
  comment: string;
  question: string;
  answer: string;
  kbs?: (string)[];
  skills?: (string)[];
  from?: string;
  run?: string;
}

export interface CoreFileDiff {
  path: string;
  rows?: (CoreDiffRow)[];
  binary?: boolean;
  note?: string;
  since?: string;
}

export interface CoreFilePreview {
  path: string;
  rel?: string;
  name: string;
  size: number;
  mod: string;
  kind: string;
  mime?: string;
  text: string;
  data?: string;
  truncated?: boolean;
  entries: (string)[];
  matches?: (string)[];
}

export interface CoreFlowAIActions {
  hasAI: boolean;
  allowed: (string)[];
}

export interface CoreFlowCommand {
  step: string;
  title: string;
  command: string;
  approved: boolean;
  kind?: string;
}

export interface CoreFlowCredential {
  name: string;
  source: string;
  env: string;
  envSet: boolean;
  via: string;
  optional?: boolean;
  desc: string;
  tools: (string)[];
}

export interface CoreFlowMetrics {
  executed: number;
  completed: number;
  failed: number;
  stopped: number;
  toolExecutions: number;
  aiCalls: number;
  hoursSaved: number;
  hoursOwnerSet: number;
  hoursEstimated: number;
  hoursReview: number;
  usage: StoreUsage;
  projectRuns: number;
  projectHours: number;
  top: (CoreFlowTotals)[];
}

export interface CoreFlowOption {
  title: string;
  summary: string;
  why?: string;
  flow: FlowFlow;
  issues: (FlowIssue)[];
  errors: number;
  aiSteps: number;
  tools: (string)[];
  deterministic: boolean;
  recommended?: boolean;
  changes?: (string)[];
  kept?: number;
  rewrite?: boolean;
  fixes?: number;
  test: FlowDryTest;
  trial?: FlowDryResult | null;
}

export interface CoreFlowPreview {
  output: string;
  error?: string;
}

export interface CoreFlowSkillResult {
  name: string;
  paths: (string)[];
}

export interface CoreFlowState {
  flow: FlowFlow | null;
  issues: (FlowIssue)[];
  notes?: (string)[];
  tests?: (FlowTestResult)[];
}

export interface CoreFlowTotals {
  flow: string;
  runs: number;
  completed: number;
  tools: number;
  hoursSaved: number;
  costUsd: number;
  premium: number;
  last: string;
  minutesFrom?: string;
  minutesEach?: number;
}

export interface CoreGenTrace {
  tool: ExtensionExtension;
  prompt: string;
  reply: string;
  why?: string;
  model?: string;
  ms: number;
}

export interface CoreGenTurn {
  revision: number;
  ask?: string;
  why?: string;
  test?: string;
}

export interface CoreGenerateRequest {
  prompt: string;
  runsIn: string;
  connects: (string)[];
  draft?: ExtensionExtension | null;
  change?: string;
  failure?: ExtensionTestResult | null;
  question?: string;
  attachments?: (string)[];
  model?: string;
  history?: (CoreGenTurn)[];
}

export interface CoreGitHubSkill {
  name: string;
  desc?: string;
  path: string;
  files: (string)[];
  scripts: number;
  exists?: boolean;
  problem?: string;
}

export interface CoreGitHubSkillImport {
  link: string;
  names: (string)[];
  replace: boolean;
}

export interface CoreGitHubSkillList {
  source: string;
  commit?: string;
  skills: (CoreGitHubSkill)[];
}

export interface CoreGitHubUser {
  login?: string;
  host?: string;
  name?: string;
  first?: string;
  why?: string;
}

export interface CoreGlossaryTerm {
  term: string;
  meaning?: string;
  aliases?: string;
  units?: (string)[];
  requirements?: (string)[];
}

export interface CoreHarnessRole {
  id: string;
  name: string;
}

export interface CoreHarnessStep {
  rule: HarnessStepRule;
  title: string;
  assignment: HarnessAssignment;
  doc?: HarnessDoc | null;
  persona?: HarnessPersona | null;
  knowledge?: (CoreKBUse)[];
  compliance?: (HarnessCompliance)[];
  complianceFound?: boolean;
  enforced?: boolean;
  reviews: (HarnessReview)[];
  blocking?: (string)[];
}

export interface CoreHarnessView {
  feature: TraceFeature;
  roles: (CoreHarnessRole)[];
  people: (HarnessPerson)[];
  steps: (CoreHarnessStep)[];
  record: (HarnessEntry)[];
  proposals: (TraceProposal)[];
  me: string;
}

export interface CoreHomeStatus {
  home: string;
  data: string;
  projects: string;
  legacy: boolean;
  requested?: ApphomeRequest | null;
  moved?: ApphomeMoved | null;
  lastError?: string;
  inUse: string;
  canMove: boolean;
}

export interface CoreHoursRules {
  stepHours: (CoreStepHours)[];
  flowStepMinutes: Record<string, number>;
  defaults: (CoreStepHours)[];
  setBy?: string;
  setAt?: string;
  selfReportLimit: number;
}

export interface CoreHousekeepingSettings {
  playgroundDays: number;
  historyDays: number;
  resultsDays: number;
  deleteArchivedDays: number;
  archiveFolderDays: number;
  lastRun?: string;
  lastArchived?: number;
  lastPruned?: number;
  lastDeleted?: number;
  lastFreed?: number;
}

export interface CoreImpact {
  requirements: (CoreImpactReq)[];
  files: (CoreImpactFile)[];
}

export interface CoreImpactFile {
  path: string;
  why: string;
  risk: string;
}

export interface CoreImpactReq {
  id: string;
  kind: string;
  text: string;
  files: (string)[];
  tests: (string)[];
}

export interface CoreImportedFile {
  name: string;
  kind: string;
  removed?: (string)[];
  ids?: (string)[];
}

export interface CoreInfo {
  version: string;
  workspace: string;
  agent: string;
  model: string;
  hasToken: boolean;
  agents: (AgentStatus)[];
  storeDir: string;
  node: string;
  languages: Record<string, (string)[]>;
  langOrder: (string)[];
  runtimes: (string)[];
  os: string;
  runner?: string;
  startFolder?: string;
  newWindow?: boolean;
}

export interface CoreInstallStep {
  label: string;
  command: string;
}

export interface CoreKBAddon {
  kb: string;
  name: string;
  path: string;
  added: boolean;
}

export interface CoreKBBuildState {
  workspace: KbbuildWorkspace;
  sources: (KbbuildSource)[];
  indexed?: string;
  gathered?: KbbuildGathered | null;
  structure?: KbbuildStructured | null;
}

export interface CoreKBChange {
  key: string;
  title: string;
  heading?: string;
  before: string;
  after?: string;
  remove?: boolean;
  stamp: string;
  by: string;
  note?: string;
}

export interface CoreKBChanges {
  changes: (CoreKBChange)[];
  unchanged: number;
  runs?: (string)[];
}

export interface CoreKBChatResult {
  kb: CoreKnowledgeBase;
  file: string;
  error?: string;
}

export interface CoreKBChatTurn {
  run?: string;
  q: string;
  answer?: string;
}

export interface CoreKBDiagramEdit {
  title: string;
  kind: string;
  text: string;
  questions: (KbbuildQuestion)[];
}

export interface CoreKBDoc {
  name: string;
  title: string;
  kind: string;
  table?: string;
  columns?: (ChatColumn)[];
  rows?: number;
  passages?: number;
  bytes: number;
  passages?: (ChatPassage)[];
  head?: (string)[];
  rowsShown?: ((string)[])[];
  more?: boolean;
  file?: string;
}

export interface CoreKBEntryFix {
  entry: string;
  before: string;
  after: string;
  problems: (KbskillProblem)[];
  run?: string;
}

export interface CoreKBFromChat {
  kb: string;
  name: string;
  desc?: string;
  title: string;
  file?: string;
  turns: (CoreKBChatTurn)[];
  sources?: (CoreKBSource)[];
}

export interface CoreKBHit {
  name: string;
  title: string;
  heading?: string;
  text: string;
  kind?: string;
  type?: string;
  version: string;
}

export interface CoreKBItemText {
  key: string;
  doc: string;
  title: string;
  heading?: string;
  text: string;
  original: string;
  stamp: string;
  edited?: string;
  versions: (KbbuildVersion)[];
}

export interface CoreKBOrder {
  keys: (string)[];
  run?: string;
}

export interface CoreKBPage {
  doc: string;
  part?: string;
  text: string;
  stamp: string;
}

export interface CoreKBPageSave {
  kb: string;
  doc: string;
  stamp: string;
  text: string;
  from?: string;
}

export interface CoreKBPageVersion {
  id: string;
  at: string;
  why: string;
  size: number;
  sections?: (string)[];
}

export interface CoreKBPageVersionText {
  id: string;
  at: string;
  why: string;
  size: number;
  sections?: (string)[];
  text: string;
}

export interface CoreKBPartition {
  entries: (KbbuildPlan)[];
  run?: string;
}

export interface CoreKBResection {
  doc: string;
  text: string;
  from: string;
  stamp: string;
  sections: (CoreKBSection)[];
  lost?: (string)[];
  run?: string;
}

export interface CoreKBSection {
  doc: string;
  part?: string;
  index: number;
  level: number;
  title: string;
  anchor: string;
  kind: string;
  type: string;
  summary?: string;
  keywords?: (string)[];
  guessed?: boolean;
  body: string;
  stamp: string;
}

export interface CoreKBSectionEdit {
  kb: string;
  doc: string;
  index: number;
  at?: number | null;
  stamp: string;
  title: string;
  kind: string;
  type: string;
  summary: string;
  keywords: (string)[];
  body: string;
}

export interface CoreKBSectionRedo {
  section: CoreKBSection;
  lost?: (string)[];
  run?: string;
  draft?: string;
}

export interface CoreKBSource {
  kind: string;
  value: string;
  args?: Record<string, string>;
}

export interface CoreKBSourceRead {
  key: string;
  documents: number;
  filtered?: number;
  skipped?: (string)[];
}

export interface CoreKBStats {
  documents: number;
  passages: number;
  tables: number;
  bytes: number;
  skipped?: (string)[];
  kept?: number;
  sources?: (CoreKBSourceRead)[];
}

export interface CoreKBUse {
  id: string;
  name: string;
  key: string;
  documents: number;
  indexed: boolean;
  missing?: boolean;
}

export interface CoreKeychainStatus {
  available: boolean;
  found: boolean;
  where: string;
}

export interface CoreKnowledgeBase {
  id: string;
  name: string;
  desc?: string;
  sources: (CoreKBSource)[];
  indexed?: string;
  stats: CoreKBStats;
  indexVersion?: number;
  use?: string;
}

export interface CoreKnowledgeEntries {
  kb: string;
  name?: string;
  desc?: string;
  files?: (string)[];
  source?: string;
  markdown: string;
}

export interface CoreLibraryExport {
  path: string;
  name: string;
  files: number;
  bytes: number;
  skipped: (string)[];
  notes?: (string)[];
}

export interface CoreLibraryImport {
  imported: (string)[];
  skipped: (string)[];
  notes?: (string)[];
}

export interface CoreLibraryItem {
  kind: string;
  id: string;
  name: string;
  desc?: string;
  exists: boolean;
}

export interface CoreLibraryPreview {
  path: string;
  exported: string;
  items: (CoreLibraryItem)[];
}

export interface CoreLibrarySave {
  kind: string;
  name: string;
  content: string;
  oldPath: string;
}

export interface CoreLibrarySelection {
  kbs: (string)[];
  connectors: (string)[];
  skills: (string)[];
}

export interface CoreLinkPage {
  url: string;
  title: string;
  text: string;
  signedIn: boolean;
  problem?: string;
  error?: string;
}

export interface CoreListLayout {
  tools: CoreListSection;
  flows: CoreListSection;
}

export interface CoreListSection {
  headings: (string)[];
  items: Record<string, string>;
}

export interface CoreLiveRun {
  id: string;
  step: string;
  state: string;
  gate?: string;
  usage: StoreUsage;
}

export interface CoreMCPImportResult {
  server: string;
  tools: (string)[];
  info?: string;
}

export interface CoreMapProblem {
  doc: string;
  line?: number;
  unit?: string;
  link?: string;
  why: string;
}

export interface CoreMemoryChange {
  status?: string;
  pinned?: boolean | null;
  text?: string;
  everywhere?: boolean | null;
}

export interface CoreMetrics {
  project: {
  filesCreated: number;
  files: number;
  rules: number;
  hoursSaved: number;
  usage: StoreUsage;
};
  allTime: {
  timesUsed: number;
  hoursSaved: number;
  usage: StoreUsage;
};
  hoursSelf: number;
  perStep: (CoreStepHours)[];
  recent: (CoreRecentRun)[];
  flows: CoreFlowMetrics;
  range: CoreMetricsRange;
  entries: number;
  over: (CoreMetricsPeriod)[];
  overUnit: string;
  bySource: (CoreSourceTotals)[];
}

export interface CoreMetricsPeriod {
  start: string;
  flowRuns: number;
  flowDone: number;
  steps: number;
  aiUses: number;
  costUsd: number;
  premium: number;
  tokens: number;
  hoursSaved: number;
}

export interface CoreMetricsRange {
  from: string;
  to: string;
}

export interface CoreMetricsRow {
  at: string;
  runId?: string;
  source: string;
  name: string;
  step: string;
  project: string;
  workspace: string;
  agent: string;
  model: string;
  state: string;
  in: number;
  out: number;
  cached: number;
  cost: number;
  premium: number;
  calls: number;
  tools: number;
  files: number;
  hours: number;
  hoursHow?: string;
  hoursFrom?: string;
  reviewHours?: number;
  ms: number;
}

export interface CoreNewWindowResult {
  focused: boolean;
  name?: string;
}

export interface CoreNotifySettings {
  reviews: boolean;
  gates: boolean;
  permissions: boolean;
  longRuns: boolean;
  longRunMinutes: number;
  costLimits: boolean;
  whenFocusedToo: boolean;
}

export interface CoreOpenHint {
  text: string;
  session: string;
  when: string;
}

export interface CoreOpenQuestions {
  doc?: string;
  questions: (string)[];
}

export interface CorePackageView {
  saved: ExtensionPackageSettings;
  detected: ExtensionPackageSettings;
  caches: string;
  tools: Record<string, boolean>;
}

export interface CorePackedRows {
  cols: (string)[];
  text: (string)[];
  dict: (string)[];
  base: number;
  rows: ((unknown)[])[];
}

export interface CorePermissionRule {
  tool: string;
  match?: string;
  kind?: string;
  added?: string;
  sig?: string;
  off?: boolean;
}

export interface CorePersonaUse {
  feature?: string;
  step: string;
  run?: string;
  at: string;
  how: string;
}

export interface CorePersonaVersion {
  version: number;
  source: string;
  hash: string;
  current: boolean;
  kept: boolean;
  text?: string;
  diff?: (HarnessDiffLine)[];
  changed?: HarnessEntry | null;
  runs: (CorePersonaUse)[];
}

export interface CorePin {
  dashboard: string;
  page: string;
  tile?: string;
}

export interface CorePinView {
  pin: CorePin;
  dashboardName: string;
  pageTitle: string;
  tile?: DashboardTileView | null;
  tiles?: number;
  summary?: string;
  alerts?: number;
  missing?: boolean;
}

export interface CorePresentationStyles {
  styles: (BuiltinDeckStyle)[];
  dir: string;
  problems: (string)[];
}

export interface CoreProjectPreferences {
  path: string;
  text: string;
  exists: boolean;
}

export interface CoreProjectSecret {
  name: string;
  desc?: string;
  updated: string;
  readable: boolean;
}

export interface CorePromptOptions {
  model?: string;
  tools: boolean;
  parents?: (string)[];
  title?: string;
  ask?: string;
  interactive?: boolean;
  readDirs?: (string)[];
  memory?: boolean;
  noPreferences?: boolean;
  permissions?: string;
  web?: boolean | null;
  work?: string;
  dashboard?: boolean;
}

export interface CoreQuestionAnswer {
  question: string;
  answer: string;
}

export interface CoreQuestionRequest {
  id: string;
  title?: string;
  intro?: string;
  for?: string;
  questions: (BuiltinQuestion)[];
  run_id?: string;
  step?: string;
  asked: string;
  deadline: string;
}

export interface CoreQueueView {
  id: number;
  workspace: string;
  flow: string;
  trigger: string;
  why: string;
  vars?: Record<string, string>;
  chain?: (string)[];
  attempt?: number;
  notBefore?: string;
  queued: string;
  flowName: string;
  triggerName: string;
}

export interface CoreRecentRun {
  name: string;
  at: string;
  approved: number;
  steps: number;
  files: number;
  hours: number;
  status: string;
}

export interface CoreRecipeMatch {
  id: string;
  question: string;
  sql: string;
  uses: number;
  lastUsed: string;
}

export interface CoreRerunInput {
  id: string;
  title: string;
  output: string;
  editable: boolean;
}

export interface CoreRerunPlan {
  stepId: string;
  title: string;
  received: (CoreRerunInput)[];
  inputs: (FlowInput)[];
  values: Record<string, string>;
  reused: (string)[];
  rerun: (string)[];
}

export interface CoreRerunRequest {
  runId: string;
  stepId: string;
  inputs?: Record<string, string>;
  received?: Record<string, string>;
}

export interface CoreRevision {
  id: string;
  at: string;
  work: string;
  kind: string;
  doc: string;
  reason: string;
  run?: string;
  before: string;
  after: string;
  state: string;
  by?: string;
  when?: string;
  later?: (string)[];
}

export interface CoreRunDigest {
  id: string;
  kind: string;
  title: string;
  ask: string;
  answer: string;
  state: string;
  started: string;
  ended?: string;
  agent: string;
  model?: string;
  usage: StoreUsage;
  parents?: (string)[];
  results?: string;
  files?: (string)[];
  outputs?: (FlowrunFlowOutputState)[];
  missing?: boolean;
  workflow?: string;
}

export interface CoreRunHours {
  found: boolean;
  ask?: boolean;
  hours: number;
  review?: number;
  how: string;
  from?: string;
}

export interface CoreRunResults {
  id: string;
  dir: string;
  abs: string;
  files: (string)[];
  ready: boolean;
}

export interface CoreSavedEntries {
  kb: CoreKnowledgeBase;
  files: (string)[];
  ids: (string)[];
  problems?: (KbskillProblem)[];
}

export interface CoreScriptDraft {
  fileName: string;
  content: string;
  summary: string;
}

export interface CoreScriptRequest {
  description: string;
  language: string;
  fileName: string;
  current?: string;
  model?: string;
}

export interface CoreSecretInputState {
  name: string;
  source: string;
  found: boolean;
  where: string;
}

export interface CoreSecretKeyStatus {
  store: string;
  locked: boolean;
  path?: string;
}

export interface CoreSecretRefUse {
  store: string;
  name: string;
  flows: (string)[];
  found: boolean;
}

export interface CoreSecretState {
  name: string;
  source: string;
  env: string;
  envSet: boolean;
  via: string;
  optional?: boolean;
}

export interface CoreSendPlan {
  format: string;
  pages?: (string)[];
  channel: string;
  days?: (string)[];
  time?: string;
  filters?: string;
}

export interface CoreSkillFileSave {
  skill: string;
  path: string;
  content: string;
  oldPath: string;
}

export interface CoreSkillVersion {
  version: string;
  saved: string;
  source?: string;
  note?: string;
  hash: string;
  path: string;
  dir: string;
  current?: boolean;
}

export interface CoreSkillVersionList {
  name: string;
  current?: string;
  changed: boolean;
  versions: (CoreSkillVersion)[];
}

export interface CoreSlice {
  n: number;
  name: string;
  detail?: string;
  done: boolean;
  check?: string;
  verdict?: string;
  passed: boolean;
  capability?: string;
  commit?: string;
  aside?: boolean;
}

export interface CoreSliceProgress {
  folder?: string;
  slices: (CoreSlice)[];
  done: number;
  passed: number;
  left: number;
  next?: CoreSlice | null;
  work?: CoreSlice | null;
  why?: string;
  aside?: (CoreSlice)[];
}

export interface CoreSnapshotOptions {
  format?: string;
  pages?: (string)[];
  scope: DashboardScope;
  dark?: boolean;
  noNotes?: boolean;
}

export interface CoreSourceTotals {
  source: string;
  label: string;
  uses: number;
  failed: number;
  usage: StoreUsage;
  project: StoreUsage;
}

export interface CoreSpaceUse {
  name: string;
  path: string;
  bytes: number;
}

export interface CoreSpecDoc {
  name: string;
  path: string;
  tokens: number;
  sections: number;
}

export interface CoreSpecFolder {
  name: string;
  label: string;
  entries: number;
}

export interface CoreSpecKitSetup {
  version: string;
  integration: string;
  created: (string)[];
  updated: (string)[];
  kept: (string)[];
  context: (string)[];
  info: SpeckitInfo;
}

export interface CoreSpecProject {
  name: string;
  label: string;
  current: boolean;
  version?: string;
  integration?: string;
  constitution: boolean;
  done: number;
  steps: number;
  next: string;
}

export interface CoreSpecRead {
  run: string;
  step: string;
  calls: number;
  read: number;
  total: number;
  at: string;
}

export interface CoreSpecReport {
  features: (TraceFeature)[];
  feature: TraceFeature;
  system?: string;
  items: (TraceItem)[];
  docs: (CoreSpecDoc)[];
  total: number;
  reads?: (CoreSpecRead)[];
  template: boolean;
  matrix: TraceMatrix;
  compat?: string;
  needsPrep?: boolean;
}

export interface CoreSpecWaiting {
  step: string;
  title: string;
  review: number;
  failed: number;
}

export interface CoreStepFix {
  runId: string;
  flowId: string;
  stepId: string;
  before: FlowNode;
  node: FlowNode;
  why: string;
  changes: (string)[];
  issues: (FlowIssue)[];
  usage: StoreUsage;
}

export interface CoreStepFixRequest {
  runId: string;
  stepId: string;
  prompt?: string;
  expected?: string;
  model?: string;
}

export interface CoreStepHours {
  step: string;
  hours: number;
}

export interface CoreStepLead {
  id: string;
  name: string;
  version: number;
  knowledge: (CoreKBUse)[];
}

export interface CoreStepQueueItem {
  id: string;
  text: string;
  phase?: string;
  links?: (string)[];
  test?: boolean;
  p?: boolean;
  ticked?: boolean;
  state: string;
  run?: string;
  runs?: number;
  note?: string;
  by?: string;
  verified?: boolean;
  evidence?: string;
  at?: string;
}

export interface CoreStepQueueView {
  step: string;
  tracked: boolean;
  kind?: string;
  reports: boolean;
  runs: string;
  auto: boolean;
  itemUsd: number;
  itemTokens: number;
  parallel: number;
  feature?: string;
  items: (CoreStepQueueItem)[];
  open: number;
  complete: boolean;
  running: boolean;
  current?: (string)[];
  stopping?: boolean;
  approved: boolean;
  error?: string;
}

export interface CoreToolCategory {
  category: string;
  set?: boolean;
}

export interface CoreToolConnection {
  args: Record<string, string>;
  updated: string;
}

export interface CoreToolExport {
  file: string;
  warnings?: (string)[];
}

export interface CoreToolGuideDraft {
  guide: ExtensionToolGuide;
  why?: string;
}

export interface CoreToolImportItem {
  tool: ExtensionBundledTool;
  exists: boolean;
  managed: boolean;
  suggest: string;
  files?: (string)[];
}

export interface CoreToolImportPreview {
  tools: (CoreToolImportItem)[];
  extensions?: (CoreExtImportItem)[];
}

export interface CoreToolImportResult {
  imported: (string)[];
  skipped: (string)[];
  notes?: (string)[];
}

export interface CoreToolInspect {
  params: (ExtensionParam)[];
  changes: (ExtensionParamChange)[];
  source: string;
  notes?: (string)[];
}

export interface CoreToolRefine {
  params: (ExtensionParam)[];
  output?: FlowSchema | null;
  tests?: (ExtensionToolTest)[];
  why?: string;
  changes: (ExtensionParamChange)[];
  notes?: (string)[];
}

export interface CoreToolRun {
  args: Record<string, unknown>;
  problems?: (string)[];
  command?: string;
  output: string;
  error?: string;
  ok: boolean;
  durationMs: number;
  checks: (ExtensionTestCheck)[];
  install?: string;
}

export interface CoreToolTestResult {
  name: string;
  pass: boolean;
  run: CoreToolRun;
}

export interface CoreTrackReq {
  id: string;
  text: string;
  module?: string;
  units?: (string)[];
  tests?: (string)[];
  kind?: string;
  inBaseline: boolean;
}

export interface CoreTrackReqs {
  track: string;
  work: string;
  folder: string;
  all: (string)[];
  source: string;
  baseline: CoreBaseline;
  reqs: (CoreTrackReq)[];
}

export interface CoreTrackSuggestion {
  track: string;
  name: string;
  why: string;
  step: string;
}

export interface CoreTrackWork {
  track: string;
  name: string;
  folder: string;
  all: (string)[];
  closed: boolean;
  verdict?: string;
  passed: boolean;
  docs: (CoreWorkDoc)[];
  impact?: CoreImpact | null;
  untested: number;
  slices?: (CoreSlice)[];
  baseline: CoreBaseline;
}

export interface CoreTriggerState {
  hash: string;
  since: string;
  nextRun?: string;
  lastRun?: string;
  lastRunId?: string;
  lastStatus?: string;
  lastError?: string;
  runs: number;
  missed: number;
  done?: boolean;
  queued?: number;
  watching?: (string)[];
  watchError?: string;
  secrets?: Record<string, string>;
  checked?: string;
  seen?: (string)[];
  value?: string;
}

export interface CoreTriggerView {
  flowId: string;
  flowName: string;
  trigger: FlowTrigger;
  state: CoreTriggerState;
  describe: string;
  upcoming: (string)[];
  secretsNeeded: (string)[];
  secretsSaved: (string)[];
  keyIn: string;
  notHere?: boolean;
}

export interface CoreTrustedAdmin {
  id: string;
  name: string;
  publicKey: string;
  source: string;
}

export interface CoreUserPreferences {
  text: string;
  timezone: string;
  chats: boolean;
  flows: boolean;
}

export interface CoreValueSettings {
  hourlyRate: number;
  currency: string;
  premiumPrice: number;
  usdRate: number;
}

export interface CoreWizApplied {
  draft: string;
  flow: string;
  chat?: string;
  dashboard?: string;
  at: string;
}

export interface CoreWizComponent {
  name: string;
  kind?: string;
  tool?: string;
  inputs?: (string)[];
  why?: string;
}

export interface CoreWizDraft {
  id: string;
  title: string;
  summary: string;
  why?: string;
  version: number;
  parent?: string;
  feedback?: string;
  flow: FlowFlow;
  issues: (FlowIssue)[];
  errors: number;
  aiSteps: number;
  tools: (string)[];
  test: FlowDryTest;
  trial?: FlowDryResult | null;
  runs?: (string)[];
  changes?: (string)[];
  recommended?: boolean;
  applied?: string;
  discarded?: boolean;
}

export interface CoreWizIO {
  name: string;
  type?: string;
  description?: string;
  required?: boolean;
  destination?: string;
}

export interface CoreWizIntent {
  often?: string;
  noAI?: boolean;
  chat?: boolean;
  dashboard?: boolean;
  start?: string;
  trigger?: FlowTrigger | null;
  sources?: (CoreWizSource)[];
  conversation?: string;
  tools?: string;
  runs?: (string)[];
  executed?: string;
}

export interface CoreWizLogEntry {
  at: string;
  phase: string;
  summary: string;
  prompt?: string;
  answer?: string;
  error?: string;
  durationMs?: number;
  usage: StoreUsage;
}

export interface CoreWizNewTool {
  name: string;
  desc: string;
  params?: (ExtensionParam)[];
  output?: string;
}

export interface CoreWizPlanInfo {
  tools: (CoreWizPlanTool)[];
  steps: (string)[];
  risks: (string)[];
  components?: (CoreWizComponent)[];
  newTools?: (CoreWizNewTool)[];
}

export interface CoreWizPlanTool {
  name: string;
  why: string;
}

export interface CoreWizQuestion {
  id: string;
  req?: string;
  topic?: string;
  text: string;
  kind?: string;
  options?: (string)[];
  why?: string;
  suggested?: string;
  answer?: string;
  round?: number;
}

export interface CoreWizReq {
  id: string;
  text: string;
  status: string;
  unclear?: string;
}

export interface CoreWizSecret {
  name: string;
  usedBy?: string;
  source?: string;
  env?: string;
  why?: string;
}

export interface CoreWizSource {
  kind: string;
  value: string;
  label?: string;
  args?: Record<string, string>;
  detail?: string;
}

export interface CoreWizSpec {
  inputs: (CoreWizIO)[];
  outputs: (CoreWizIO)[];
  constraints: (string)[];
  secrets: (CoreWizSecret)[];
}

export interface CoreWizardEdit {
  request?: string | null;
  requirements?: (CoreWizReq)[];
  spec?: CoreWizSpec | null;
  answers?: Record<string, string>;
  plan?: string | null;
  model?: string | null;
  title?: string | null;
  phase?: string;
}

export interface CoreWizardSession {
  id: string;
  title: string;
  created: string;
  updated: string;
  phase: string;
  request: string;
  model?: string;
  requirements: (CoreWizReq)[];
  questions: (CoreWizQuestion)[];
  spec: CoreWizSpec;
  plan?: string;
  planInfo?: CoreWizPlanInfo | null;
  drafts: (CoreWizDraft)[];
  log: (CoreWizLogEntry)[];
  usage: StoreUsage;
  applied?: (CoreWizApplied)[];
  notes?: (string)[];
  intent?: CoreWizIntent | null;
}

export interface CoreWizardSummary {
  id: string;
  title: string;
  phase: string;
  updated: string;
  drafts: number;
  unclear: number;
}

export interface CoreWorkAreaSpace {
  project: (CoreSpaceUse)[];
  data: CoreSpaceUse;
  total: number;
}

export interface CoreWorkDoc {
  name: string;
  title: string;
  path: string;
  markdown: string;
}

export interface CoreWorkRef {
  ref: string;
  kind: string;
  title: string;
  track?: string;
  closed?: boolean;
  verdict?: string;
  current?: boolean;
}

export interface CoreWorkflowEstimate {
  step?: string;
  title?: string;
  unit: string;
  low: number;
  high: number;
  model?: string;
  runs?: (string)[];
  basis?: string;
  steps: (CoreEstimate)[];
}

export interface CoreWorkflowSpend {
  runs: number;
  premiumRequests: number;
  costUSD: number;
}

export interface CoreWorkspaceState {
  root: string;
  name: string;
  profile: WorkflowProfile | null;
  libraries: (WorkflowLibrary)[];
  workflow: WorkflowWorkflow | null;
  extensions: (ExtensionExtension)[];
  fileCount: number;
  specKit: boolean;
  speckit: SpeckitInfo;
  projects: (CoreSpecProject)[];
  storage: string;
  dataDir?: string;
  fresh?: boolean;
  movedOut?: string;
  library?: LibraryReport | null;
}

export interface CoreZipResult {
  path: string;
  name: string;
  files: number;
  bytes: number;
  skipped: (string)[];
}

export interface CrashlogReport {
  at: string;
  kind: string;
  path: string;
  text: string;
}

export interface DashboardAlert {
  id: string;
  name?: string;
  tile: string;
  when: string;
  value?: number;
  match?: string;
  severity: string;
  for?: number;
  notify?: boolean;
  flow?: string;
  inputs?: Record<string, string>;
}

export interface DashboardAlertEvent {
  at: string;
  kind: string;
  text?: string;
}

export interface DashboardAlertState {
  firing: boolean;
  since?: string;
  streak?: number;
  lastRun?: string;
  checked?: string;
  value?: string;
  text?: string;
  snoozed?: string;
  acked?: boolean;
  held?: boolean;
  history?: (DashboardAlertEvent)[];
}

export interface DashboardBinding {
  flow: string;
  dataset: string;
}

export interface DashboardCardView {
  title: string;
  fields: ((string)[])[];
  status?: string;
  row?: Record<string, string>;
}

export interface DashboardClick {
  do: string;
  column?: string;
  filter?: string;
  page?: string;
  values?: Record<string, string>;
  flow?: string;
  url?: string;
}

export interface DashboardDashboard {
  version: number;
  id: string;
  name: string;
  description?: string;
  style?: string;
  pages: (DashboardPage)[];
  refresh?: DashboardRefresh | null;
  schedule?: DashboardSchedule | null;
  filters?: (DashboardFilter)[];
  filterBar?: string;
  applyByButton?: boolean;
  alerts?: (DashboardAlert)[];
  quietHours?: DashboardQuietHours | null;
  updated?: string;
}

export interface DashboardFilter {
  id: string;
  label: string;
  column?: string;
  kind: string;
  control?: string;
  choices?: (string)[];
  dependsOn?: string;
  min?: number | null;
  max?: number | null;
  step?: number;
  op?: string;
  default?: DashboardFilterValue | null;
  inputs?: (DashboardFilterInput)[];
}

export interface DashboardFilterInput {
  flow: string;
  input: string;
}

export interface DashboardFilterValue {
  one?: string;
  many?: (string)[];
  lo?: number | null;
  hi?: number | null;
  days?: number;
  from?: string;
  to?: string;
  on?: boolean | null;
}

export interface DashboardFilterView {
  id: string;
  control: string;
  choices?: (string)[];
  min?: number | null;
  max?: number | null;
}

export interface DashboardFlowInfo {
  id: string;
  name: string;
  exists: boolean;
  live?: DashboardLive | null;
  lastRun?: string;
  lastState?: string;
  lastAt?: string;
  lastError?: string;
}

export interface DashboardLayer {
  id: string;
  kind: string;
  name?: string;
  shape?: string;
  x?: string;
  y?: string;
  text?: string;
  html?: string;
  when?: string;
  rules?: (DashboardStatusRule)[];
  value?: string;
  min?: number | null;
  max?: number | null;
  from?: number;
  to?: number;
  click?: DashboardClick | null;
}

export interface DashboardLive {
  run: string;
  status: string;
  started: string;
}

export interface DashboardMark {
  kind: string;
  x: number;
  y: number;
  text?: string;
  html?: string;
  status?: string;
  size?: number;
  fields?: Record<string, string>;
  title?: string;
  layer: string;
  row: number;
}

export interface DashboardNote {
  id: string;
  tile: string;
  point?: string;
  text: string;
  author?: string;
  at: string;
  until?: string;
}

export interface DashboardPage {
  id: string;
  title: string;
  hidden?: boolean;
  tiles: (DashboardTile)[];
}

export interface DashboardPageView {
  id: string;
  title: string;
  tiles: (DashboardTileView)[];
}

export interface DashboardPictureView {
  asset: string;
  svg?: string;
  image?: string;
  shapes: (DashboardShapeStyle)[];
  marks: (DashboardMark)[];
  missing?: (string)[];
  rows?: (Record<string, string>)[];
  statuses?: Record<string, number>;
  problem?: string;
}

export interface DashboardPoint {
  label: string;
  value: number;
}

export interface DashboardQuietHours {
  from: string;
  to: string;
}

export interface DashboardRefresh {
  runWhenStale?: boolean;
  every?: number;
}

export interface DashboardRowPage {
  columns: (string)[];
  rows: ((string)[])[];
  total: number;
  page: number;
  size: number;
}

export interface DashboardRowQuery {
  page: number;
  size: number;
  sort?: string;
  desc?: boolean;
  search?: string;
}

export interface DashboardSchedule {
  enabled: boolean;
  schedule: FlowSchedule;
  catchUp?: boolean;
  forEach?: string;
}

export interface DashboardScope {
  values?: Record<string, DashboardFilterValue>;
  select?: Record<string, string>;
  match?: Record<string, string>;
}

export interface DashboardShapeStyle {
  id: string;
  status?: string;
  amount?: number | null;
  stroke?: number | null;
  rotate?: number | null;
  level?: number | null;
  text?: string | null;
  hidden?: boolean;
  motion?: boolean | null;
  title?: string;
  layer: string;
  row: number;
}

export interface DashboardStatusRule {
  when?: string;
  status: string;
}

export interface DashboardSummary {
  id: string;
  name: string;
  pages: number;
  tiles: number;
  updated: string;
}

export interface DashboardTile {
  id: string;
  type: string;
  title?: string;
  w?: number;
  h?: number;
  data?: DashboardBinding | null;
  value?: string;
  chart?: string;
  by?: string;
  columns?: (string)[];
  text?: string;
  flows?: (string)[];
  freshHours?: number;
  missing?: string;
  empty?: string;
  asset?: string;
  layers?: (DashboardLayer)[];
  html?: string;
  heading?: string;
  fields?: (string)[];
  rules?: (DashboardStatusRule)[];
  click?: DashboardClick | null;
  follow?: boolean;
  compare?: string;
}

export interface DashboardTileAlert {
  severity: string;
  text: string;
  acked?: boolean;
  snoozed?: boolean;
}

export interface DashboardTileView {
  id: string;
  type: string;
  title: string;
  w: number;
  h: number;
  state: string;
  note?: string;
  tone?: string;
  action?: string;
  actionRun?: string;
  updating?: boolean;
  flow?: string;
  flowName?: string;
  run?: string;
  at?: string;
  ago?: string;
  value?: string;
  number?: number | null;
  change?: number | null;
  spark?: (number)[];
  since?: string;
  chart?: string;
  points?: (DashboardPoint)[];
  table?: DashboardRowPage | null;
  text?: string;
  flows?: (DashboardFlowInfo)[];
  status?: string;
  alert?: DashboardTileAlert | null;
  notes?: (DashboardNote)[];
  picture?: DashboardPictureView | null;
  html?: string;
  card?: DashboardCardView | null;
}

export interface DashboardVersion {
  id: string;
  at: string;
  change: string;
  author?: string;
}

export interface ExtensionBundledTool {
  name: string;
  desc: string;
  lang?: string;
  params: (ExtensionParam)[];
  secrets?: (ExtensionSecret)[];
  perms?: (string)[];
  command: string;
  script?: string;
  deps?: (string)[];
  output?: FlowSchema | null;
  outputBy?: Record<string, Record<string, FlowSchema | null>>;
  prompt?: string;
  tags?: (string)[];
  guide?: ExtensionToolGuide | null;
  files?: Record<string, string>;
}

export interface ExtensionCheck {
  label: string;
  ok: boolean;
}

export interface ExtensionCopilotExt {
  name: string;
  source: string;
  dir: string;
  entry: string;
  desc: string;
  readme?: string;
  tools: (ExtensionCopilotExtTool)[];
  files: (string)[];
  size: number;
  deps: Record<string, string>;
  modules: boolean;
  inProject: boolean;
  projectSame: boolean;
  fromUser: boolean;
}

export interface ExtensionCopilotExtTool {
  name: string;
  desc: string;
}

export interface ExtensionExtension {
  name: string;
  desc: string;
  kind: string;
  scope: string;
  status: string;
  lang?: string;
  params: (ExtensionParam)[];
  secrets: (ExtensionSecret)[];
  perms: (string)[];
  command: string;
  script?: string;
  scriptPath?: string;
  prompt?: string;
  testPrompt?: string;
  testFiles?: (string)[];
  sampleTest?: string;
  call?: Record<string, unknown>;
  output?: FlowSchema | null;
  outputBy?: Record<string, Record<string, FlowSchema | null>>;
  tests?: (ExtensionToolTest)[];
  guide?: ExtensionToolGuide | null;
  metaAt?: string;
  revision: number;
  approved: boolean;
  approvedAt?: string;
  hash?: string;
  lastTest?: ExtensionTestResult | null;
  deps?: (string)[];
  dir?: string;
  tool?: string;
  entry?: string;
  tree?: string;
  managed?: ExtensionManagedInfo | null;
}

export interface ExtensionMCPServer {
  name: string;
  command: string;
  env: (ExtensionSecret)[];
  source: string;
  remote?: string;
  imported: boolean;
  changed?: boolean;
  tools: (string)[];
}

export interface ExtensionManagedInfo {
  version: number;
  signedBy: string;
  signer: string;
  signedAt: string;
  status: string;
}

export interface ExtensionManagedLibrary {
  name: string;
  desc: string;
  content: string;
  files?: Record<string, string>;
  version: number;
  signedBy: string;
  signer: string;
  signedAt: string;
  signature: string;
  status?: string;
  source?: string;
}

export interface ExtensionPackageSettings {
  proxy: {
  http: string;
  https: string;
  noProxy: string;
};
  caFile: string;
  npm: {
  registry: string;
};
  pip: {
  indexUrl: string;
  extraIndexUrl: string;
  trustedHost: string;
};
  go: {
  proxy: string;
  private: string;
  noSumDb: string;
  sumDb: string;
  insecure: string;
  toolchain: string;
};
  maven: {
  mirrorUrl: string;
  mirrorOf: string;
};
  applyToAgents: boolean;
}

export interface ExtensionParam {
  name: string;
  type: string;
  required: boolean;
  desc: string;
  schema?: FlowSchema | null;
  enum?: (string)[];
  format?: string;
  default?: string;
  example?: string;
}

export interface ExtensionParamChange {
  param: string;
  what: string;
}

export interface ExtensionRegistryCheck {
  ecosystem: string;
  url: string;
  ok: boolean;
  status: string;
  via: string;
  ms: number;
}

export interface ExtensionSecret {
  name: string;
  desc: string;
  source?: string;
  env?: string;
  optional?: boolean;
}

export interface ExtensionTestCheck {
  label: string;
  ok: boolean;
  note?: string;
}

export interface ExtensionTestResult {
  pass: boolean;
  summary: string;
  checks: (ExtensionCheck)[];
  output: string;
  at: string;
  steps: (ExtensionTestStep)[];
}

export interface ExtensionTestStep {
  k: string;
  v: string;
}

export interface ExtensionToolExample {
  title: string;
  text?: string;
  args: Record<string, string>;
  sample?: string;
  result?: string;
}

export interface ExtensionToolExpect {
  fail?: boolean;
  contains?: (string)[];
  fields?: (string)[];
}

export interface ExtensionToolGuide {
  summary?: string;
  when?: (string)[];
  how?: (string)[];
  examples?: (ExtensionToolExample)[];
  updated?: string;
}

export interface ExtensionToolMeta {
  params: (ExtensionParam)[];
  output?: FlowSchema | null;
  tests?: (ExtensionToolTest)[];
}

export interface ExtensionToolTest {
  name: string;
  args: Record<string, unknown>;
  expect: ExtensionToolExpect;
}

export interface FeaturesEdition {
  name: string;
  on: (string)[];
  all: (FeaturesInfo)[];
  signed: boolean;
  problem: string;
  commit: string;
}

export interface FeaturesInfo {
  id: string;
  label: string;
}

export interface FlowAction {
  type: string;
  path?: string;
  tool?: string;
  args?: Record<string, string>;
}

export interface FlowAfterFlow {
  flow: string;
  on?: (string)[];
}

export interface FlowBranch {
  id: string;
  label?: string;
  when?: FlowCond | null;
  hint?: string;
}

export interface FlowChatTool {
  id: string;
  title: string;
  desc?: string;
  steps: (string)[];
}

export interface FlowCond {
  match?: string;
  rules?: (FlowRule)[];
}

export interface FlowContext {
  text?: string;
  files?: (string)[];
}

export interface FlowCostLimit {
  maxTokens?: number;
  maxUsd?: number;
  maxPremiumRequests?: number;
  maxAiCalls?: number;
  warnPercent?: number;
}

export interface FlowCtxReport {
  budget: number;
  used: number;
  condensed?: boolean;
  focus?: (string)[];
  sources: (FlowCtxSourceUse)[];
}

export interface FlowCtxSource {
  kind: string;
  label?: string;
  paths?: (string)[];
  text?: string;
  query?: string;
  url?: string;
  kb?: string;
  priority?: string;
}

export interface FlowCtxSourceUse {
  id: string;
  label: string;
  kind: string;
  tokens: number;
  kept: number;
  chunks: number;
  keptChunks: number;
  duplicates?: number;
  offTopic?: number;
  note?: string;
}

export interface FlowData {
  inputs: Record<string, string>;
  steps: Record<string, string>;
  context: string;
  skills: string;
  input: string;
  inputFile?: string;
  output: string;
  flow: string;
  files?: Record<string, string>;
  item?: string;
  itemIndex?: number;
  itemCount?: number;
  loops?: Record<string, FlowLoopItem>;
}

export interface FlowDryCheck {
  label: string;
  ok: boolean;
  note?: string;
}

export interface FlowDryExpect {
  step: string;
  notEmpty?: boolean;
  contains?: (string)[];
  fields?: (string)[];
}

export interface FlowDryResult {
  ok: boolean;
  steps: (FlowDryStep)[];
  checks: (FlowDryCheck)[];
  inputs?: Record<string, string>;
}

export interface FlowDryStep {
  id: string;
  title: string;
  type: string;
  status: string;
  mocked?: boolean;
  output?: string;
  error?: string;
  path?: string;
  runs?: number;
}

export interface FlowDryTest {
  inputs?: Record<string, string>;
  mocks?: Record<string, unknown>;
  expect?: (FlowDryExpect)[];
}

export interface FlowEdge {
  from: string;
  to: string;
  branch?: string;
}

export interface FlowFileWatch {
  paths: (string)[];
  ignore?: (string)[];
  ops?: (string)[];
  wait?: number;
  whileClosed?: boolean;
}

export interface FlowFlow {
  version: number;
  id: string;
  name: string;
  description?: string;
  group?: string;
  tags?: (string)[];
  inputs: (FlowInput)[];
  context: FlowContext;
  noPreferences?: boolean;
  skills: (FlowSkill)[];
  nodes: (FlowNode)[];
  edges: (FlowEdge)[];
  triggers?: (FlowTrigger)[];
  tests?: (FlowFlowTest)[];
  vars?: (FlowVar)[];
  secrets?: (FlowSecretVar)[];
  minutesSaved?: number;
  costLimit?: FlowCostLimit | null;
  reviewMinutes?: number;
  updated?: string;
  parent?: string;
  revision?: number;
  designed?: string;
  rev?: string;
  repairs?: (string)[];
}

export interface FlowFlowTest {
  id: string;
  name: string;
  test: FlowDryTest;
}

export interface FlowInput {
  name: string;
  label: string;
  type: string;
  required?: boolean;
  default?: string;
  files?: (string)[];
  options?: (string)[];
  accept?: string;
  description?: string;
  source?: string;
  keychain?: FlowKeychainRef | null;
  env?: string;
}

export interface FlowIssue {
  node?: string;
  level: string;
  message: string;
}

export interface FlowKeychainRef {
  service?: string;
  account?: string;
  kind?: string;
}

export interface FlowLoopItem {
  item: string;
  index: number;
  count: number;
}

export interface FlowMeasure {
  as?: string;
  fn: string;
  field?: string;
  arg?: string;
}

export interface FlowNode {
  id: string;
  type: string;
  title?: string;
  x: number;
  y: number;
  note?: string;
  review?: boolean;
  publish?: FlowPublish | null;
  retries?: number;
  retryDelay?: number;
  onError?: string;
  errorOutput?: string;
  tool?: string;
  args?: Record<string, string>;
  connector?: string;
  instruction?: string;
  prompt?: string;
  model?: string;
  instructions?: string;
  skills?: (FlowSkill)[];
  flowSkillsOff?: boolean;
  outputSchema?: FlowSchema | null;
  perItem?: boolean;
  batchSize?: number;
  pair?: string;
  goal?: string;
  rounds?: number;
  approve?: string;
  sources?: (FlowCtxSource)[];
  budget?: number;
  condense?: boolean;
  mode?: string;
  separator?: string;
  template?: string;
  op?: string;
  expr?: string;
  replace?: string;
  source?: string;
  split?: string;
  filter?: string;
  field?: string;
  max?: number;
  unique?: boolean;
  continueOnError?: boolean;
  parallel?: number;
  branches?: (FlowBranch)[];
  decide?: string;
  confidence?: number;
  unsure?: string;
  cond?: FlowCond | null;
  groupBy?: (string)[];
  measures?: (FlowMeasure)[];
  orderBy?: (string)[];
  starters?: (string)[];
  costLimit?: number;
  format?: string;
  actions?: (FlowAction)[];
}

export interface FlowOnKnowledge {
  kb: string;
  on?: (string)[];
}

export interface FlowProp {
  Name: string;
  Schema: FlowSchema | null;
}

export interface FlowPublish {
  name: string;
  label?: string;
  format?: string;
  keep?: number;
}

export interface FlowRule {
  field?: string;
  op?: string;
  value?: string;
  every?: boolean;
  ignoreCase?: boolean;
  group?: FlowCond | null;
}

export interface FlowSchedule {
  mode: string;
  at?: string;
  every?: number;
  unit?: string;
  time?: string;
  days?: (string)[];
  until?: string;
  count?: number;
}

export interface FlowSchema {
  type?: string;
  description?: string;
  properties?: (FlowProp)[];
  required?: (string)[];
  items?: FlowSchema | null;
  enum?: (unknown)[];
  format?: string;
}

export interface FlowSecretVar {
  name: string;
  desc?: string;
}

export interface FlowSkill {
  path: string;
  name?: string;
  mode?: string;
  version?: string;
}

export interface FlowStepShape {
  in?: FlowSchema | null;
  out?: FlowSchema | null;
  item?: FlowSchema | null;
  rows?: FlowSchema | null;
  source: string;
}

export interface FlowSummary {
  id: string;
  name: string;
  description?: string;
  steps: number;
  outputs: number;
  updated: string;
  parent?: string;
  revision?: number;
  group?: string;
  tags?: (string)[];
  keywords?: (string)[];
  chat?: boolean;
}

export interface FlowTestResult {
  id: string;
  name: string;
  result: FlowDryResult;
}

export interface FlowTrigger {
  id: string;
  kind: string;
  name?: string;
  enabled: boolean;
  schedule?: FlowSchedule | null;
  after?: FlowAfterFlow | null;
  files?: FlowFileWatch | null;
  watch?: FlowWatch | null;
  knowledge?: FlowOnKnowledge | null;
  inputs?: Record<string, string>;
  catchUp?: boolean;
  ifBusy?: string;
  retries?: number;
  retryWait?: number;
}

export interface FlowVar {
  name: string;
  value: string;
  desc?: string;
}

export interface FlowWatch {
  tool: string;
  args?: Record<string, string>;
  every: number;
  mode: string;
  path?: string;
  key?: string;
  each?: boolean;
}

export interface FlowrunFlowChoice {
  id: string;
  label: string;
  hint?: string;
}

export interface FlowrunFlowDecision {
  action: string;
  prompt?: string;
  command?: string;
  output?: string;
  node?: FlowNode | null;
  save?: boolean;
  branch?: string;
}

export interface FlowrunFlowOutputState {
  node: string;
  title: string;
  format: string;
  content: string;
  item?: string;
  saved?: (string)[];
  copied?: boolean;
  show?: boolean;
  tools?: (string)[];
  errors?: (string)[];
}

export interface FlowrunFlowReview {
  step: string;
  title: string;
  type: string;
  output: string;
  round?: number;
  rounds?: number;
  verdict?: string;
  reason?: string;
  history?: (FlowrunImproveRound)[];
  choices?: (FlowrunFlowChoice)[];
  suggested?: string;
}

export interface FlowrunFlowRunChat {
  role: string;
  session?: string;
  tool?: string;
}

export interface FlowrunFlowRunOptions {
  inputs: Record<string, string>;
  trigger?: FlowrunRunTrigger | null;
  files?: Record<string, (string)[]>;
  review: string;
  repeat: number;
  forEach?: FlowrunForEach | null;
  timeoutMinutes: number;
  stepTimeoutSeconds: number;
  startAt?: string;
  skip: (string)[];
  stopAfter: string;
  model: string;
  reuse?: Record<string, FlowrunReusedStep>;
  saveSecrets?: (string)[];
  chat?: FlowrunFlowRunChat | null;
  background?: boolean;
}

export interface FlowrunFlowRunState {
  id: string;
  flowId: string;
  flowName: string;
  status: string;
  error?: string;
  started: string;
  ended?: string;
  options: FlowrunFlowRunOptions;
  steps: (FlowrunFlowStepState)[];
  outputs: (FlowrunFlowOutputState)[];
  usage: StoreUsage;
  agent: string;
  model?: string;
  pass: number;
  passes: number;
  item: number;
  items: number;
  itemLabel?: string;
  review?: FlowrunFlowReview | null;
  changes?: (string)[];
  minutesSaved: number;
  minutesFrom?: string;
  reviewMinutes?: number;
  trial?: FlowrunFlowTrial | null;
}

export interface FlowrunFlowStepState {
  id: string;
  title: string;
  type: string;
  tool?: string;
  status: string;
  output?: string;
  truncated?: boolean;
  error?: string;
  started?: string;
  ended?: string;
  durationMs: number;
  attempts: number;
  notes?: (string)[];
  usage: StoreUsage;
  iteration?: number;
  iterations?: number;
  failedItems?: number;
  rounds?: (FlowrunImproveRound)[];
  args?: Record<string, unknown>;
  why?: string;
  context?: FlowCtxReport | null;
  confidence?: number;
  branches?: (string)[];
  path?: string;
  inputFile?: string;
  outputFile?: string;
}

export interface FlowrunFlowTrial {
  baseRun: string;
  steps: (FlowrunTrialStep)[];
  reused: (string)[];
  applied?: boolean;
  draft?: string;
  from?: string;
  edited?: (string)[];
  inputsChanged?: (string)[];
  savedAs?: string;
  against?: string;
  againstFlow?: string;
  changed?: (string)[];
}

export interface FlowrunForEach {
  input: string;
  split: string;
  filter: string;
  max: number;
}

export interface FlowrunImproveRound {
  round: number;
  by: string;
  done: boolean;
  reason?: string;
  changes?: string;
  file?: string;
}

export interface FlowrunReusedStep {
  output: string;
  branches?: (string)[];
}

export interface FlowrunRunTrigger {
  kind: string;
  id: string;
  name?: string;
  chain?: (string)[];
  attempt?: number;
  vars?: Record<string, string>;
}

export interface FlowrunTrialStep {
  id: string;
  before: FlowNode;
  node: FlowNode;
  why?: string;
}

export interface HarnessAssignment {
  step: string;
  responsible: (string)[];
  approver: string;
  waiver?: string;
  at?: string;
  by?: string;
}

export interface HarnessCompliance {
  standard: string;
  status: string;
  reason: string;
  design?: string;
  hash: string;
  waiver?: HarnessEntry | null;
}

export interface HarnessDiffLine {
  op: string;
  text: string;
}

export interface HarnessDismissal {
  by: string;
  reason: string;
  at: string;
}

export interface HarnessDoc {
  doc: string;
  version: string;
  hash?: string;
  approvedVersion?: string;
  approvedBy?: string;
  approvedAt?: string;
  approvedHash?: string;
  stale: boolean;
}

export interface HarnessEntry {
  at: string;
  version?: string;
  step?: string;
  persona?: string;
  personaVersion?: string;
  person?: string;
  item?: string;
  action: string;
  description?: string;
  run?: string;
  doc?: string;
  hash?: string;
  responsible?: (string)[];
  approver?: string;
  waiver?: string;
}

export interface HarnessFinding {
  id: string;
  severity: string;
  where?: string;
  finding: string;
  why?: string;
  fix?: string;
  owner?: string;
  dismissed?: HarnessDismissal | null;
}

export interface HarnessPerson {
  name: string;
  email?: string;
  roles?: (string)[];
}

export interface HarnessPersona {
  id: string;
  name: string;
  version: number;
  knowledge: (string)[];
  standards: (string)[];
  body: string;
  text: string;
  hash: string;
  source: string;
  leads: (string)[];
  supports: (string)[];
  trackLeads?: (HarnessTrackStepLead)[];
  builtin: boolean;
  warnings?: (string)[];
}

export interface HarnessReview {
  id: string;
  step: string;
  persona: string;
  personaName: string;
  personaVersion?: string;
  run?: string;
  at: string;
  ended?: string;
  state: string;
  summary?: string;
  findings: (HarnessFinding)[];
  error?: string;
}

export interface HarnessStepRule {
  step: string;
  lead: string;
  support?: (string)[];
  responsible: (string)[];
  doc?: string;
}

export interface HarnessTrackStepLead {
  cmd: string;
  title: string;
  tracks: (string)[];
}

export interface KbbuildClass {
  type: string;
  sure: number;
  by: string;
}

export interface KbbuildConflict {
  id: string;
  topic: string;
  sides: (KbbuildSide)[];
  choice?: string;
  use?: string;
  note?: string;
  pinned?: (string)[];
  found: string;
}

export interface KbbuildConfluenceTarget {
  on: boolean;
  link?: string;
  secret?: string;
  auth?: string;
  exists?: string;
}

export interface KbbuildConnectorTarget {
  on: boolean;
  tool?: string;
  map?: Record<string, string>;
}

export interface KbbuildCounts {
  kept: number;
  keptByYou: number;
  repeat: number;
  offTopic: number;
  overBudget: number;
  leftByYou: number;
  edited: number;
  conflicts: number;
}

export interface KbbuildDiagram {
  id: string;
  title: string;
  kind?: string;
  image: string;
  file: string;
  name: string;
  text?: string;
  questions?: (KbbuildQuestion)[];
  by?: string;
  at?: string;
  run?: string;
  added: string;
  versions?: (KbbuildVersion)[];
}

export interface KbbuildEdit {
  text: string;
  by: string;
  at: string;
  note?: string;
  doc?: string;
  title?: string;
  heading?: string;
  versions?: (KbbuildVersion)[];
}

export interface KbbuildEntryView {
  id: string;
  num: number;
  title: string;
  type: string;
  items: (string)[];
  part?: number;
  parts?: number;
  markdown?: string;
  stamp?: string;
  by?: string;
  written?: string;
  versions?: (KbbuildVersion)[];
  pack: string;
  kind: string;
  words: number;
  stale: boolean;
  problems: (KbskillProblem)[];
  block: boolean;
  sources: (string)[];
}

export interface KbbuildGathered {
  settings: KbbuildSettings;
  focus?: (string)[];
  total: number;
  used: number;
  cap: number;
  planned: number;
  items: (KbbuildItem)[];
  sources: (KbbuildSourceSum)[];
  counts: KbbuildCounts;
  conflicts: (KbbuildConflict)[];
  lost?: (KbbuildLost)[];
}

export interface KbbuildItem {
  key: string;
  doc: string;
  title: string;
  heading?: string;
  source?: string;
  kind?: string;
  type?: string;
  preview: string;
  tokens: number;
  kept: boolean;
  reason: string;
  pin?: string;
  batch?: number;
  repeatOf?: string;
  edited?: string;
  conflict?: string;
}

export interface KbbuildItemType {
  key: string;
  type: string;
  pack: string;
  sure: number;
  by: string;
  entry?: string;
}

export interface KbbuildLost {
  key: string;
  doc: string;
  title: string;
  heading?: string;
  text: string;
}

export interface KbbuildOrigin {
  title: string;
  source: string;
  file: string;
  turns: number;
  at: string;
}

export interface KbbuildOutcome {
  target: string;
  entry?: string;
  title: string;
  action: string;
  link?: string;
  page?: string;
  note?: string;
}

export interface KbbuildPlan {
  id: string;
  num: number;
  title: string;
  type: string;
  items: (string)[];
  part?: number;
  parts?: number;
  markdown?: string;
  stamp?: string;
  by?: string;
  written?: string;
  versions?: (KbbuildVersion)[];
}

export interface KbbuildPublishSettings {
  drafts: boolean;
  into?: string;
  intoName?: string;
  path?: string;
  storage?: boolean;
  confluence: KbbuildConfluenceTarget;
  connector: KbbuildConnectorTarget;
}

export interface KbbuildPublished {
  kb?: string;
  files?: (string)[];
  last?: KbbuildReport | null;
}

export interface KbbuildQuestion {
  q: string;
  a?: string;
}

export interface KbbuildReport {
  dry: boolean;
  at: string;
  outcomes: (KbbuildOutcome)[];
  counts: Record<string, number>;
  left?: (KbbuildOutcome)[];
}

export interface KbbuildSettings {
  goal?: string;
  budget?: number;
  batches?: number;
  priority?: Record<string, string>;
}

export interface KbbuildSide {
  key: string;
  says: string;
}

export interface KbbuildSource {
  key: string;
  label: string;
  kind: string;
}

export interface KbbuildSourceSum {
  key: string;
  label: string;
  kind: string;
  priority: string;
  items: number;
  kept: number;
  tokens: number;
  keptTokens: number;
}

export interface KbbuildStructured {
  types: (KbbuildTypeInfo)[];
  items: (KbbuildItemType)[];
  entries: (KbbuildEntryView)[];
  packs: Record<string, number>;
  unsure: number;
  unplaced: (string)[];
  written: number;
  blocked: number;
}

export interface KbbuildTypeInfo {
  name: string;
  pack: string;
  label: string;
  pick: string;
  headings: (string)[];
}

export interface KbbuildVersion {
  text: string;
  by: string;
  at: string;
}

export interface KbbuildWorkspace {
  kb: string;
  step?: string;
  settings: KbbuildSettings;
  pins?: Record<string, string>;
  edits?: Record<string, KbbuildEdit>;
  order?: (string)[];
  conflicts?: (KbbuildConflict)[];
  classes?: Record<string, KbbuildClass>;
  entries?: (KbbuildPlan)[];
  group?: string;
  from?: KbbuildOrigin | null;
  diagrams?: (KbbuildDiagram)[];
  publish: KbbuildPublishSettings;
  published: KbbuildPublished;
  updated?: string;
}

export interface KbpagesPage {
  id: string;
  title: string;
  parent?: string;
  kind: string;
  type: string;
  domain?: string;
  purpose?: string;
  keywords?: (string)[];
  implements?: (string)[];
  owner?: string;
  sources?: (string)[];
  stamp?: string;
  file?: string;
  missing?: (string)[];
  error?: string;
}

export interface KbpagesTree {
  name: string;
  pages: (KbpagesPage)[];
}

export interface KbskillProblem {
  entry: number;
  title?: string;
  check: string;
  block: boolean;
  text: string;
}

export interface LibraryReport {
  added?: number;
  same?: number;
  renamed?: (string)[];
  kept?: string;
  from?: (string)[];
}

export interface MemoryMemory {
  id: string;
  flow: string;
  family: string;
  session: string;
  kind: string;
  topic?: string;
  area?: string;
  argsSig?: string;
  text: string;
  detail?: string;
  labels?: (string)[];
  tags?: string;
  status: string;
  pinned?: boolean;
  uses: number;
  created: string;
  lastUsed: string;
}

export interface MemorySummary {
  session: string;
  flow: string;
  family: string;
  argsSig?: string;
  summary: string;
  topics?: (string)[];
  openQuestions?: (string)[];
  compactedThrough: string;
  updated: string;
}

export interface SpeckitInfo {
  initialized: boolean;
  version?: string;
  integration?: string;
  integrations?: (string)[];
  constitution: boolean;
  project: string;
  available: string;
  downloading: boolean;
  progress: string;
  error: string;
}

export interface StoreAuditEntry {
  at: string;
  workspace?: string;
  actor?: string;
  action: string;
  subject?: string;
  decision?: string;
  detail?: string;
  run?: string;
  source?: string;
  prev?: string;
  hash?: string;
}

export interface StoreBackupFile {
  name: string;
  path: string;
  bytes: number;
  at: string;
}

export interface StoreDBInfo {
  open: boolean;
  error?: string;
  path: string;
  bytes: number;
  runs: number;
  lessons: number;
  toolCalls: number;
  queued: number;
  backups: (StoreBackupFile)[];
  folder: string;
}

export interface StoreHit {
  run: StoreRun;
  field: string;
  snippet: string;
  matches: number;
}

export interface StoreLesson {
  id: number;
  workspace: string;
  flow: string;
  step: string;
  text: string;
  source: string;
  runId?: string;
  created: string;
  used: number;
  lastUsed?: string;
  off?: boolean;
}

export interface StoreRun {
  id: string;
  workspace: string;
  workflow: string;
  step: string;
  agent: string;
  model?: string;
  state: string;
  reason?: string;
  started: string;
  ended?: string;
  events: number;
  usage: StoreUsage;
  kind?: string;
  title?: string;
  ask?: string;
  parents?: (string)[];
  job?: string;
  results?: string;
  owner?: number;
  trigger?: string;
  triggerName?: string;
  archived?: boolean;
  archivedAt?: string;
  group?: string;
}

export interface StoreToolStat {
  tool: string;
  calls: number;
  failed: number;
  recent: (boolean)[];
  typicalMs: number;
  lastAt: string;
  lastOk?: string;
  lastError?: string;
  lastFailAt?: string;
}

export interface StoreUsage {
  input_tokens: number;
  output_tokens: number;
  cached_tokens: number;
  premium_requests: number;
  model_calls: number;
  cost_usd: number;
  tool_calls: number;
  tool_errors: number;
  files_created: number;
  files_modified: number;
  duration_ms: number;
}

export interface TraceEARS {
  pattern?: string;
  system?: string;
  clauses?: (string)[];
  response?: string;
  findings?: (TraceFinding)[];
}

export interface TraceFeature {
  name: string;
  dir: string;
  current: boolean;
}

export interface TraceFinding {
  code: string;
  level: string;
  message: string;
  fix?: string;
}

export interface TraceGap {
  code: string;
  id?: string;
  level: string;
  message: string;
}

export interface TraceItem {
  id: string;
  kind: string;
  text: string;
  hash: string;
  section?: string;
  line?: number;
  pattern?: string;
  doc?: string;
  links?: (string)[];
  title?: string;
  phase?: string;
  done?: boolean;
  test?: boolean;
  parallel?: boolean;
  code?: (string)[];
  phases?: Record<string, TracePhase | null>;
  status?: string;
  supersededBy?: string;
  reason?: string;
  statusAt?: string;
  statusBy?: string;
  version?: number;
  prior?: (TracePrior)[];
  added: string;
  changed?: string;
  removed?: string;
  ears?: TraceEARS | null;
}

export interface TraceMatrix {
  rows: (TraceRow)[];
  gaps: (TraceGap)[];
  designs: number;
  tasks: number;
  tasksDone: number;
  untraced: number;
  hasPlan: boolean;
  hasTasks: boolean;
  requirements: number;
}

export interface TracePhase {
  state: string;
  run?: string;
  runs?: number;
  note?: string;
  verified?: boolean;
  evidence?: string;
  files?: (string)[];
  tests?: (string)[];
  coverage?: number | null;
  by?: string;
  at: string;
}

export interface TracePrior {
  version: number;
  text: string;
  hash: string;
  until: string;
}

export interface TraceProposal {
  id: string;
  item: string;
  supersededBy?: string;
  reason: string;
  source: string;
  by: string;
  at: string;
  state: string;
  decidedBy?: string;
  decidedAt?: string;
  note?: string;
}

export interface TraceRow {
  id: string;
  text: string;
  pattern?: string;
  design: (string)[];
  clarified: (string)[];
  tasks: (string)[];
  tasksDone: number;
  tests: (string)[];
  code: (string)[];
  verified: number;
  status: string;
  supersededBy?: string;
}

export interface WorkflowBudget {
  maxTokens: number;
  maxUsd: number;
  maxPremiumRequests: number;
}

export interface WorkflowFolder {
  path: string;
  note: string;
}

export interface WorkflowLibrary {
  id: string;
  name: string;
  kind: string;
  note: string;
  path: string;
  scope: string;
  dir?: string;
  files: (string)[];
  managed?: WorkflowLibraryManaged | null;
  versions?: (string)[];
  version?: string;
}

export interface WorkflowLibraryManaged {
  version: number;
  signer: string;
  signedAt: string;
  status: string;
  source: string;
}

export interface WorkflowOptions {
  rules: boolean;
  global: boolean;
  project: boolean;
  diagrams: boolean;
  tools: boolean;
}

export interface WorkflowProfile {
  lang: string;
  build: string;
  global: (string)[];
  globalMode: string;
  project: (string)[];
  projectMode: string;
  folders: (WorkflowFolder)[];
  foldersMode: string;
  rules: (WorkflowRule)[];
  rulesMode?: string;
  diagrams: Record<string, string>;
  specProject?: string;
  track?: string;
  skillUse?: Record<string, WorkflowSkillUse>;
}

export interface WorkflowQueue {
  runs?: string;
  auto?: boolean;
  itemUsd?: number;
  itemTokens?: number;
  parallel?: number;
}

export interface WorkflowRule {
  id: string;
  text: string;
  files?: (string)[];
}

export interface WorkflowRunContext {
  rules?: (string)[] | null;
  tools?: (string)[] | null;
  knowledge?: (string)[];
  connectors?: (string)[];
}

export interface WorkflowSkillUse {
  mode?: string;
  version?: string;
}

export interface WorkflowStep {
  id: string;
  title: string;
  cmd: string;
  ask?: string;
  placeholder?: string;
  template?: string;
  input: string;
  instructions: string;
  feedback?: string;
  options: WorkflowOptions;
  gate: boolean;
  retries: number;
  optional?: boolean;
  status: string;
  lastRun?: string;
  rejected?: boolean;
  queue?: WorkflowQueue | null;
}

export interface WorkflowWorkflow {
  version: number;
  id: string;
  name: string;
  model?: string;
  budget: WorkflowBudget;
  since?: string;
  context: WorkflowRunContext;
  steps: (WorkflowStep)[];
  autopilot?: boolean;
  sliceLoop?: boolean;
  sliceCommands?: boolean;
  autoModels?: boolean;
}

export interface WorkflowstudioTextFile {
  name: string;
  text: string;
}

export interface Backend {
  AckDashboardAlert(a1: string, a2: string): Promise<void>;
  AddDashboardNote(a1: string, a2: DashboardNote): Promise<DashboardNote>;
  AddFlowLesson(a1: string, a2: string, a3: string): Promise<StoreLesson>;
  AddKBAddon(a1: string): Promise<void>;
  AddKnowledgeDiagram(a1: string, a2: string, a3: string): Promise<CoreKBBuildState>;
  AdminPolicySnippet(): Promise<string>;
  AdminStatus(): Promise<CoreAdminStatus>;
  AgentTools(): Promise<(CoreAgentTool)[]>;
  AllRuns(a1: number): Promise<(StoreRun)[]>;
  AllowFlowTriggers(a1: string): Promise<void>;
  AnalyzeKnowledgeDiagram(a1: string, a2: string, a3: string): Promise<CoreKBBuildState>;
  AnswerOpenQuestions(a1: string, a2: (CoreQuestionAnswer)[]): Promise<string>;
  AnswerPermission(a1: string, a2: string, a3: string): Promise<void>;
  AnswerQuestions(a1: string, a2: (BuiltinAnswer)[], a3: boolean): Promise<void>;
  AnswerSecrets(a1: string, a2: Record<string, string>, a3: boolean): Promise<void>;
  ApplyFeedback(a1: CoreFeedbackProposal): Promise<CoreFeedbackApplied>;
  ApplyKnowledgeChanges(a1: string, a2: (CoreKBChange)[]): Promise<CoreKBBuildState>;
  ApplyRevision(a1: string): Promise<CoreRevision>;
  ApplyStepFix(a1: string): Promise<CoreFlowState>;
  ApproveDoc(a1: string, a2: string, a3: string): Promise<CoreHarnessView>;
  ApproveExtension(a1: string): Promise<ExtensionExtension>;
  ApproveFlowCommands(a1: string, a2: (string)[]): Promise<(CoreFlowCommand)[]>;
  ApproveQueue(a1: string, a2: string): Promise<void>;
  ArchiveChatSession(a1: string, a2: string, a3: boolean): Promise<ChatSession>;
  ArchiveRuns(a1: (string)[], a2: boolean): Promise<number>;
  ArchiveTool(a1: string): Promise<CoreArchiveResult>;
  AssignStep(a1: string, a2: (string)[], a3: string, a4: string): Promise<CoreHarnessView>;
  AttachChatFile(a1: string, a2: string, a3: string, a4: string): Promise<ChatData>;
  AuditRecord(a1: CoreAuditQuery): Promise<CoreAuditView>;
  BackupHistoryNow(): Promise<StoreBackupFile>;
  BringInFolder(a1: string): Promise<LibraryReport>;
  BrowserSignIn(a1: string): Promise<void>;
  BrowserSignOut(): Promise<void>;
  BrowserState(): Promise<BrowserState>;
  BrowserTestRead(a1: string): Promise<CoreBrowserTest>;
  BuildCheck(): Promise<CoreBuildCheck>;
  BuildRules(a1: string, a2: string): Promise<string>;
  BuiltinTools(): Promise<(CoreBuiltinTool)[]>;
  CallBuiltin(a1: string, a2: Record<string, unknown>): Promise<string>;
  CancelHomeMove(): Promise<CoreHomeStatus>;
  CancelQueued(a1: number): Promise<void>;
  CancelRun(a1: string): Promise<void>;
  CancelSecrets(a1: string): Promise<void>;
  ChartPNG(a1: string, a2: string): Promise<string>;
  ChatCatalog(a1: string, a2: string): Promise<(ChatEntry)[]>;
  ChatData(a1: string, a2: string, a3: string): Promise<string>;
  ChatMemory(a1: string, a2: string): Promise<(MemoryMemory)[]>;
  ChatMemoryHints(a1: string): Promise<CoreChatMemoryHints>;
  ChatMemoryOff(a1: string): Promise<boolean>;
  ChatMemorySettings(): Promise<CoreChatMemorySettings>;
  ChatMessages(a1: string, a2: string): Promise<(ChatMessage)[]>;
  ChatRecipeMatch(a1: string, a2: string): Promise<CoreRecipeMatch | null>;
  ChatSession(a1: string, a2: string): Promise<ChatSession>;
  ChatSessions(a1: string): Promise<(ChatSession)[]>;
  ChatSummaries(a1: string): Promise<(MemorySummary)[]>;
  Chatflows(): Promise<(CoreChatflowInfo)[]>;
  CheckKeychain(a1: FlowKeychainRef): Promise<CoreKeychainStatus>;
  CheckKnowledgeEntries(a1: CoreKnowledgeEntries): Promise<(KbskillProblem)[]>;
  CheckRegistries(): Promise<(ExtensionRegistryCheck)[]>;
  ChooseFolder(): Promise<string>;
  ChooseKnowledgePublishPath(a1: string, a2: string): Promise<string>;
  CleanUpNow(): Promise<CoreHousekeepingSettings>;
  ClearChatMemory(a1: string): Promise<number>;
  ClearToken(): Promise<void>;
  CodeChanges(a1: string, a2: string): Promise<CoreCodeChanges>;
  CodeMap(): Promise<CoreCodeMap>;
  Compile(): Promise<CoreBuildResult>;
  Compose(a1: string, a2: string): Promise<string>;
  CondenseKnowledgeBase(a1: string, a2: boolean): Promise<CoreCondenseState>;
  CondenseStatus(a1: string): Promise<CoreCondenseState>;
  CondensedDocument(a1: string, a2: string): Promise<CoreCondensedDocument>;
  ConfluencePage(a1: string, a2: string): Promise<CoreConfluencePageDoc>;
  ConfluenceStatus(a1: string): Promise<CoreConfluenceState>;
  ConnectorCredentials(a1: string, a2: string): Promise<(CoreConnectorCredential)[]>;
  Connectors(): Promise<(CoreConnector)[]>;
  CopilotExtensions(): Promise<(ExtensionCopilotExt)[]>;
  CorrectKnowledgeItems(a1: string, a2: (string)[], a3: string): Promise<CoreKBChanges>;
  CreateAdminKey(a1: string, a2: string): Promise<CoreAdminStatus>;
  DashboardAlerts(a1: string): Promise<(CoreAlertView)[]>;
  DashboardChatflow(a1: string): Promise<string>;
  DashboardFromFlow(a1: string): Promise<DashboardDashboard | null>;
  DashboardNotes(a1: string): Promise<(DashboardNote)[]>;
  DashboardPins(): Promise<(CorePinView)[]>;
  DashboardPreview(a1: DashboardDashboard, a2: string, a3: DashboardScope): Promise<CoreDashboardView>;
  DashboardRows(a1: string, a2: string, a3: DashboardRowQuery, a4: DashboardScope): Promise<DashboardRowPage>;
  DashboardRunAgain(a1: string, a2: string, a3: string, a4: Record<string, Record<string, string>>): Promise<CoreDashRunStarted>;
  DashboardRunFlow(a1: string, a2: string, a3: Record<string, string>): Promise<string>;
  DashboardRunPlan(a1: string, a2: string, a3: string, a4: DashboardScope): Promise<CoreDashRunPlan>;
  DashboardRunStale(a1: string): Promise<(string)[]>;
  DashboardRuns(a1: string): Promise<(CoreDashRunView)[]>;
  DashboardSnapshot(a1: string, a2: CoreSnapshotOptions): Promise<string>;
  DashboardVersions(a1: string): Promise<(DashboardVersion)[]>;
  DashboardView(a1: string, a2: string, a3: DashboardScope): Promise<CoreDashboardView>;
  Dashboards(): Promise<(DashboardSummary)[]>;
  Datasets(): Promise<(CoreDatasetInfo)[]>;
  Decide(a1: string, a2: string, a3: string, a4: string): Promise<void>;
  DecideFlow(a1: string, a2: FlowrunFlowDecision): Promise<void>;
  DecideProposal(a1: string, a2: string, a3: boolean, a4: string, a5: string): Promise<CoreHarnessView>;
  DecideWaiver(a1: string, a2: boolean, a3: string, a4: string): Promise<CoreHarnessView>;
  DeclineRevision(a1: string): Promise<CoreRevision>;
  DeleteChatSession(a1: string, a2: string): Promise<void>;
  DeleteConnector(a1: string): Promise<void>;
  DeleteDashboard(a1: string): Promise<void>;
  DeleteExtension(a1: string): Promise<void>;
  DeleteFlow(a1: string): Promise<void>;
  DeleteKnowledgeBase(a1: string): Promise<void>;
  DeleteLesson(a1: number): Promise<void>;
  DeleteManagedLibrary(a1: string): Promise<(WorkflowLibrary)[]>;
  DeleteManagedLibraryFile(a1: string, a2: string): Promise<(WorkflowLibrary)[]>;
  DeleteManagedTool(a1: string): Promise<void>;
  DeleteProjectLibrary(a1: string): Promise<(WorkflowLibrary)[]>;
  DeleteProjectSecret(a1: string): Promise<void>;
  DeleteSkillFile(a1: string, a2: string): Promise<(WorkflowLibrary)[]>;
  DeleteSkillVersion(a1: string, a2: string): Promise<CoreSkillVersionList>;
  DescribeDashboard(a1: string): Promise<CoreDashboardDraft>;
  DesignFlows(a1: CoreDesignRequest): Promise<CoreDesignResult>;
  DetectCredentials(): Promise<(CoreCredentialSource)[]>;
  DismissFinding(a1: string, a2: string, a3: string, a4: string, a5: string): Promise<CoreHarnessView>;
  DownloadSpecKit(a1: boolean): Promise<SpeckitInfo>;
  DraftSendFlow(a1: string, a2: CoreSendPlan): Promise<string>;
  EstimateWorkflow(): Promise<CoreWorkflowEstimate>;
  ExecutedIn(a1: (string)[]): Promise<string>;
  ExistingFiles(a1: (string)[]): Promise<(string)[]>;
  ExportAudit(a1: CoreAuditQuery, a2: string): Promise<string>;
  ExportChangeReport(a1: string, a2: string): Promise<string>;
  ExportChatMemory(a1: string): Promise<string>;
  ExportChatSession(a1: string, a2: string): Promise<string>;
  ExportConfluence(a1: string): Promise<string>;
  ExportFlow(a1: string): Promise<string>;
  ExportLibraryZip(a1: CoreLibrarySelection): Promise<CoreLibraryExport>;
  ExportPreset(): Promise<string>;
  ExportProjectZip(a1: boolean): Promise<CoreZipResult>;
  ExportTools(a1: (string)[], a2: (string)[]): Promise<CoreToolExport>;
  ExportTrace(a1: string, a2: string): Promise<string>;
  Extensions(): Promise<(ExtensionExtension)[]>;
  Features(): Promise<FeaturesEdition>;
  FileChanges(a1: string): Promise<CoreFileDiff>;
  FileCompare(a1: string, a2: string, a3: string): Promise<CoreFileDiff>;
  FindKnowledgeChanges(a1: string, a2: string, a3: string, a4: string): Promise<CoreKBChanges>;
  FindKnowledgeConflicts(a1: string): Promise<CoreKBBuildState>;
  FixCodeMap(): Promise<string>;
  FixFlowStep(a1: CoreStepFixRequest): Promise<CoreStepFix>;
  FixKnowledgeEntry(a1: string, a2: string, a3: string): Promise<CoreKBEntryFix>;
  FixRequirementCase(a1: string, a2: (string)[]): Promise<CoreSpecReport>;
  FlowAIActions(a1: string): Promise<CoreFlowAIActions>;
  FlowAlertTriggers(a1: string): Promise<(CoreAlertRef)[]>;
  FlowBuiltinTools(): Promise<(ExtensionExtension)[]>;
  FlowCommands(a1: string): Promise<(CoreFlowCommand)[]>;
  FlowCredentials(a1: string): Promise<(CoreFlowCredential)[]>;
  FlowFromRecipe(a1: string, a2: string): Promise<string>;
  FlowLessons(a1: string): Promise<(StoreLesson)[]>;
  FlowOps(): Promise<Record<string, unknown>>;
  FlowRun(a1: string): Promise<FlowrunFlowRunState>;
  FlowRuns(a1: number): Promise<(StoreRun)[]>;
  FlowSecretStatus(a1: string): Promise<(CoreSecretInputState)[]>;
  FlowShapes(a1: FlowFlow, a2: Record<string, string>): Promise<Record<string, FlowStepShape>>;
  FlowSkills(a1: string): Promise<CoreFlowSkillResult>;
  FlowTriggers(a1: string): Promise<(CoreTriggerView)[]>;
  FlowWrightHome(): Promise<CoreHomeStatus>;
  Flows(): Promise<(FlowSummary)[]>;
  ForgetKnowledgeEdit(a1: string, a2: string): Promise<CoreKBBuildState>;
  GenerateExtension(a1: CoreGenerateRequest): Promise<ExtensionExtension>;
  GenerateExtensionTrace(a1: CoreGenerateRequest): Promise<CoreGenTrace>;
  GenerateScript(a1: CoreScriptRequest): Promise<CoreScriptDraft>;
  GenerateToolGuide(a1: ExtensionExtension, a2: string, a3: string): Promise<CoreToolGuideDraft>;
  GitHubSkills(a1: string): Promise<CoreGitHubSkillList>;
  GitHubUser(): Promise<CoreGitHubUser>;
  GroupRuns(a1: (string)[], a2: string): Promise<void>;
  HistoryDBInfo(): Promise<StoreDBInfo>;
  HoursSavedRules(): Promise<CoreHoursRules>;
  Housekeeping(): Promise<CoreHousekeepingSettings>;
  ImportFlow(a1: string): Promise<CoreFlowState>;
  ImportGitHubSkills(a1: CoreGitHubSkillImport): Promise<(WorkflowLibrary)[]>;
  ImportLibraryZip(a1: string, a2: boolean): Promise<CoreLibraryImport>;
  ImportMCPServer(a1: ExtensionMCPServer): Promise<CoreMCPImportResult>;
  ImportTools(a1: string, a2: Record<string, string>): Promise<CoreToolImportResult>;
  IndexKnowledgeBase(a1: string): Promise<CoreKnowledgeBase>;
  Info(): Promise<CoreInfo>;
  InitSpecKit(a1: string, a2: string): Promise<CoreSpecKitSetup>;
  InspectTool(a1: ExtensionExtension): Promise<CoreToolInspect>;
  KBAddons(): Promise<(CoreKBAddon)[]>;
  KBPage(a1: string, a2: string): Promise<CoreKBPage>;
  KBPageVersionText(a1: string, a2: string, a3: string): Promise<CoreKBPageVersionText>;
  KBPageVersions(a1: string, a2: string): Promise<(CoreKBPageVersion)[]>;
  KBSections(a1: string, a2: string): Promise<(CoreKBSection)[]>;
  KeepRunAsTest(a1: string, a2: string): Promise<CoreFlowState>;
  KeychainAvailable(): Promise<boolean>;
  KnowledgeBases(): Promise<(CoreKnowledgeBase)[]>;
  KnowledgeBrief(a1: (string)[], a2: string): Promise<string>;
  KnowledgeBuild(a1: string): Promise<CoreKBBuildState>;
  KnowledgeChanged(): Promise<(string)[]>;
  KnowledgeDocument(a1: string, a2: string): Promise<CoreKBDoc>;
  KnowledgeDocuments(a1: string): Promise<(ChatEntry)[]>;
  KnowledgeEntriesPrompt(a1: string): Promise<string>;
  KnowledgeFromChat(a1: CoreKBFromChat): Promise<CoreKBChatResult>;
  KnowledgeItem(a1: string, a2: string): Promise<CoreKBItemText>;
  LastCrash(): Promise<CrashlogReport | null>;
  Libraries(): Promise<(WorkflowLibrary)[]>;
  ListFiles(): Promise<(string)[]>;
  ListLayout(): Promise<CoreListLayout>;
  Live(): Promise<CoreLiveRun | null>;
  LoadCopilotExtension(a1: string, a2: boolean, a3: boolean): Promise<CoreCopilotLoadResult>;
  LoadDashboard(a1: string): Promise<DashboardDashboard | null>;
  LoadDashboardCSS(a1: string): Promise<CoreDashboardCSS>;
  LoadFlow(a1: string): Promise<FlowFlow | null>;
  LockAdmin(): Promise<void>;
  LockSecretKey(): Promise<CoreSecretKeyStatus>;
  MCPServers(): Promise<(ExtensionMCPServer)[]>;
  ManagedLibraries(): Promise<(ExtensionManagedLibrary)[]>;
  ManagedTools(): Promise<(ExtensionExtension)[]>;
  MarkObsolete(a1: string, a2: string, a3: string, a4: string, a5: string): Promise<CoreHarnessView>;
  Metrics(): Promise<CoreMetrics>;
  MetricsIn(a1: CoreMetricsRange): Promise<CoreMetrics>;
  MetricsRows(a1: CoreMetricsRange): Promise<(CoreMetricsRow)[]>;
  MetricsRowsPacked(a1: CoreMetricsRange): Promise<CorePackedRows>;
  MetricsValue(): Promise<CoreValueSettings>;
  ModelMultipliers(): Promise<Record<string, number>>;
  Models(): Promise<(CoreAgentModels)[]>;
  MoveKBSection(a1: string, a2: string, a3: number, a4: string, a5: number): Promise<(CoreKBSection)[]>;
  MoveToUserPreferences(a1: string, a2: string): Promise<CoreUserPreferences>;
  NewDashboard(a1: string): Promise<DashboardDashboard | null>;
  NewFlow(a1: string): Promise<FlowFlow | null>;
  NextSlice(): Promise<void>;
  NotifySettings(): Promise<CoreNotifySettings>;
  OpenNewWindow(a1: string): Promise<CoreNewWindowResult>;
  OpenQuestionsOf(a1: string): Promise<CoreOpenQuestions>;
  OpenRunnerWindow(a1: string): Promise<void>;
  OpenTextFile(a1: string, a2: string): Promise<WorkflowstudioTextFile | null>;
  OpenURL(a1: string): Promise<void>;
  OpenWorkspace(a1: string): Promise<CoreWorkspaceState>;
  OrderKnowledgeItems(a1: string, a2: string): Promise<CoreKBOrder>;
  PackageSettings(): Promise<CorePackageView>;
  ParseSchema(a1: string): Promise<FlowSchema | null>;
  PendingQuestions(): Promise<(CoreQuestionRequest)[]>;
  People(): Promise<(HarnessPerson)[]>;
  PersonaHistory(a1: string): Promise<(CorePersonaVersion)[]>;
  Personas(): Promise<(HarnessPersona)[]>;
  PickCAFile(): Promise<string>;
  PickDashboardFile(a1: string, a2: string): Promise<CoreImportedFile>;
  PickDiagram(a1: string): Promise<string>;
  PickFolder(): Promise<CoreWorkspaceState>;
  PickKnowledgeFile(): Promise<string>;
  PickKnowledgeFolder(): Promise<string>;
  PickLibraryZip(): Promise<CoreLibraryPreview>;
  PinDashboard(a1: CorePin): Promise<void>;
  PinKnowledgeItems(a1: string, a2: (string)[], a3: string): Promise<CoreKBBuildState>;
  PlanCondense(a1: string): Promise<CoreCondensePlan>;
  PlanConfluence(a1: string): Promise<CoreConfluencePlan>;
  PlanKnowledgeEntries(a1: string, a2: string): Promise<CoreKBBuildState>;
  PlanRerun(a1: string, a2: string): Promise<CoreRerunPlan>;
  PrepareConfluence(a1: string, a2: (string)[]): Promise<CoreConfluenceState>;
  PrepareConnectors(a1: (string)[]): Promise<(CoreConnectorCheck)[]>;
  PrepareTracking(a1: string): Promise<string>;
  PresentationStyles(): Promise<CorePresentationStyles>;
  PreviewFile(a1: string): Promise<CoreFilePreview>;
  PreviewFlowStep(a1: FlowFlow, a2: string, a3: FlowData): Promise<CoreFlowPreview>;
  PreviewSchedule(a1: FlowSchedule): Promise<(string)[]>;
  PreviewToolImport(a1: string): Promise<CoreToolImportPreview>;
  ProjectPermissions(): Promise<(CorePermissionRule)[]>;
  ProjectPreferences(): Promise<CoreProjectPreferences>;
  ProjectSecrets(): Promise<(CoreProjectSecret)[]>;
  ProposeFeedback(a1: CoreFeedbackRequest): Promise<CoreFeedbackProposals>;
  ProtectSecretKey(a1: string): Promise<CoreSecretKeyStatus>;
  PublishFlowSkill(a1: string): Promise<CoreFlowSkillResult>;
  PublishKnowledge(a1: string, a2: KbbuildPublishSettings, a3: boolean, a4: (string)[]): Promise<KbbuildReport>;
  QueueItemAction(a1: string, a2: string, a3: string, a4: string): Promise<CoreStepQueueView>;
  ReadFile(a1: string): Promise<string>;
  ReadLinkPage(a1: string): Promise<CoreLinkPage>;
  ReadToolFile(a1: string): Promise<(ExtensionExtension)[]>;
  RecentRuns(a1: number): Promise<(CoreRunDigest)[]>;
  RedoKBSection(a1: string, a2: string, a3: number, a4: string, a5: string, a6: string): Promise<CoreKBSectionRedo>;
  RefineToolWithAI(a1: ExtensionExtension, a2: string, a3: string): Promise<CoreToolRefine>;
  RefreshChatSession(a1: string, a2: string): Promise<ChatSession>;
  RemoveCopilotExtension(a1: string): Promise<CoreArchiveResult>;
  RemoveDashboardNote(a1: string, a2: string): Promise<void>;
  RemoveFlowSkill(a1: string): Promise<CoreFlowSkillResult>;
  RemoveKBSection(a1: string, a2: string, a3: number, a4: string): Promise<(CoreKBSection)[]>;
  RemoveKnowledgeDiagram(a1: string, a2: string): Promise<CoreKBBuildState>;
  RemoveMCPServer(a1: string): Promise<(string)[]>;
  RemoveProjectPermission(a1: string, a2: string): Promise<void>;
  RemoveSecretFromKeychain(a1: string): Promise<void>;
  RenameChatSession(a1: string, a2: string, a3: string): Promise<ChatSession>;
  RenameFlow(a1: string, a2: string): Promise<CoreFlowState>;
  RenameTool(a1: string, a2: string): Promise<ExtensionExtension>;
  RenderPlantUML(a1: string): Promise<string>;
  RepartitionKnowledge(a1: string, a2: string): Promise<CoreKBPartition>;
  ReportTimeSaved(a1: string, a2: number): Promise<CoreRunHours>;
  RequestHomeMove(): Promise<CoreHomeStatus>;
  RerunFromStep(a1: CoreRerunRequest): Promise<FlowrunFlowRunState>;
  ResectionKBPage(a1: string, a2: string, a3: string): Promise<CoreKBResection>;
  ResetPersona(a1: string): Promise<(HarnessPersona)[]>;
  ResetWorkflow(): Promise<void>;
  ResolveKnowledgeConflict(a1: string, a2: string, a3: string, a4: string, a5: string): Promise<CoreKBBuildState>;
  RestoreDashboardVersion(a1: string, a2: string): Promise<DashboardDashboard | null>;
  RestoreKBPage(a1: string, a2: string, a3: string): Promise<(CoreKBSection)[]>;
  RestoreKnowledgeDiagram(a1: string, a2: string, a3: number): Promise<CoreKBBuildState>;
  RestoreKnowledgeEntry(a1: string, a2: string, a3: number): Promise<CoreKBBuildState>;
  RestoreKnowledgeItem(a1: string, a2: string, a3: number): Promise<CoreKBBuildState>;
  RevealPath(a1: string): Promise<void>;
  ReviewCondensed(a1: string, a2: (string)[], a3: string): Promise<CoreCondenseState>;
  ReviewStep(a1: string): Promise<CoreHarnessView>;
  Revisions(a1: string): Promise<(CoreRevision)[]>;
  RunAllSlices(): Promise<WorkflowWorkflow | null>;
  RunBuildCheck(): Promise<CoreBuildCheck>;
  RunChatRecipe(a1: string, a2: string, a3: string): Promise<ChatMessage>;
  RunConnector(a1: string, a2: Record<string, string>): Promise<CoreConnectorData>;
  RunEvents(a1: string): Promise<(BusEvent)[]>;
  RunEventsBrief(a1: string, a2: number): Promise<(BusEvent)[]>;
  RunFlow(a1: string, a2: FlowrunFlowRunOptions): Promise<FlowrunFlowRunState>;
  RunFlowTests(a1: string): Promise<(FlowTestResult)[]>;
  RunGroups(): Promise<(string)[]>;
  RunHoursSaved(a1: string): Promise<CoreRunHours>;
  RunPrompt(a1: string, a2: CorePromptOptions): Promise<string>;
  RunQueue(a1: string): Promise<void>;
  RunResults(a1: string): Promise<CoreRunResults>;
  RunStep(a1: string): Promise<string>;
  RunThread(a1: string): Promise<(CoreRunDigest)[]>;
  RunToolExample(a1: ExtensionExtension, a2: ExtensionToolExample, a3: Record<string, string>): Promise<CoreToolRun>;
  RunToolTests(a1: ExtensionExtension, a2: (ExtensionToolTest)[], a3: Record<string, string>): Promise<(CoreToolTestResult)[]>;
  RunToolWith(a1: ExtensionExtension, a2: Record<string, unknown>, a3: Record<string, string>, a4: ExtensionToolExpect | null): Promise<CoreToolRun>;
  RunTriggerNow(a1: string, a2: string): Promise<FlowrunFlowRunState>;
  Runs(a1: number): Promise<(StoreRun)[]>;
  SaveAttachment(a1: string, a2: string): Promise<CoreAttachment>;
  SaveBuildCommands(a1: (CoreCheckCommand)[]): Promise<CoreBuildCheck>;
  SaveChatMemorySettings(a1: CoreChatMemorySettings): Promise<CoreChatMemorySettings>;
  SaveConnector(a1: CoreConnector): Promise<CoreConnector>;
  SaveDashboard(a1: DashboardDashboard): Promise<DashboardDashboard | null>;
  SaveDashboardCSS(a1: string, a2: string): Promise<CoreDashboardCSS>;
  SaveExtension(a1: ExtensionExtension): Promise<ExtensionExtension>;
  SaveFlow(a1: FlowFlow): Promise<CoreFlowState>;
  SaveFlowVersion(a1: string, a2: FlowFlow): Promise<CoreFlowState>;
  SaveHousekeeping(a1: CoreHousekeepingSettings): Promise<CoreHousekeepingSettings>;
  SaveKBPage(a1: CoreKBPageSave): Promise<(CoreKBSection)[]>;
  SaveKBSection(a1: CoreKBSectionEdit): Promise<(CoreKBSection)[]>;
  SaveKnowledgeBase(a1: CoreKnowledgeBase): Promise<CoreKnowledgeBase>;
  SaveKnowledgeBuild(a1: string, a2: string, a3: KbbuildSettings): Promise<CoreKBBuildState>;
  SaveKnowledgeDiagram(a1: string, a2: string, a3: CoreKBDiagramEdit): Promise<CoreKBBuildState>;
  SaveKnowledgeEntries(a1: CoreKnowledgeEntries): Promise<CoreSavedEntries>;
  SaveKnowledgeEntry(a1: string, a2: string, a3: string, a4: string): Promise<CoreKBBuildState>;
  SaveKnowledgeItem(a1: string, a2: string, a3: string, a4: string): Promise<CoreKBBuildState>;
  SaveKnowledgeOrder(a1: string, a2: (string)[]): Promise<CoreKBBuildState>;
  SaveKnowledgePlan(a1: string, a2: (KbbuildPlan)[]): Promise<CoreKBBuildState>;
  SaveKnowledgePublish(a1: string, a2: KbbuildPublishSettings): Promise<CoreKBBuildState>;
  SaveListLayout(a1: CoreListLayout): Promise<CoreListLayout>;
  SaveManagedLibrary(a1: string, a2: string, a3: string): Promise<(WorkflowLibrary)[]>;
  SaveManagedLibraryFile(a1: string, a2: string, a3: string, a4: string): Promise<(WorkflowLibrary)[]>;
  SaveManagedTool(a1: ExtensionExtension): Promise<ExtensionExtension>;
  SaveMetricsValue(a1: CoreValueSettings): Promise<CoreValueSettings>;
  SaveModelMultipliers(a1: Record<string, number>): Promise<void>;
  SaveNotifySettings(a1: CoreNotifySettings): Promise<CoreNotifySettings>;
  SavePackageSettings(a1: ExtensionPackageSettings): Promise<void>;
  SavePeople(a1: (HarnessPerson)[]): Promise<(HarnessPerson)[]>;
  SavePersona(a1: string): Promise<(HarnessPersona)[]>;
  SavePlaybook(a1: string, a2: string): Promise<string>;
  SaveProfile(a1: WorkflowProfile): Promise<void>;
  SaveProjectLibrary(a1: CoreLibrarySave): Promise<(WorkflowLibrary)[]>;
  SaveRulesDoc(a1: string, a2: string): Promise<string>;
  SaveSecretToKeychain(a1: string, a2: string): Promise<void>;
  SaveSkillFile(a1: CoreSkillFileSave): Promise<(WorkflowLibrary)[]>;
  SaveSkillVersion(a1: string, a2: string, a3: string): Promise<CoreSkillVersionList>;
  SaveStepHours(a1: Record<string, number>): Promise<CoreHoursRules>;
  SaveTextFile(a1: string, a2: string): Promise<string>;
  SaveToKeychain(a1: FlowKeychainRef, a2: string): Promise<void>;
  SaveToolConnection(a1: string, a2: Record<string, string>): Promise<Record<string, CoreToolConnection>>;
  SaveToolGuide(a1: string, a2: ExtensionToolGuide | null): Promise<ExtensionExtension>;
  SaveToolMeta(a1: string, a2: ExtensionToolMeta): Promise<ExtensionExtension>;
  SaveTrialAsVersion(a1: string): Promise<CoreFlowState>;
  SaveTriggerSecrets(a1: string, a2: string, a3: Record<string, string>): Promise<(string)[]>;
  SaveUserPreferences(a1: CoreUserPreferences): Promise<CoreUserPreferences>;
  SaveWorkflow(a1: WorkflowWorkflow): Promise<void>;
  SearchHistory(a1: string, a2: number): Promise<(StoreHit)[]>;
  SearchKnowledgeBase(a1: string, a2: string, a3: string): Promise<(CoreKBHit)[]>;
  SecretInfo(a1: (ExtensionSecret)[]): Promise<(CoreSecretState)[]>;
  SecretKeyStatus(): Promise<CoreSecretKeyStatus>;
  SecretRefUses(): Promise<(CoreSecretRefUse)[]>;
  SecretStatus(a1: (string)[]): Promise<Record<string, boolean>>;
  SendChatMessage(a1: string, a2: string, a3: string, a4: (string)[]): Promise<ChatMessage>;
  SetAgent(a1: string, a2: string, a3: string): Promise<void>;
  SetAutopilot(a1: boolean): Promise<WorkflowWorkflow | null>;
  SetBrowserDomains(a1: (string)[]): Promise<BrowserState>;
  SetBrowserSignInHosts(a1: (string)[]): Promise<BrowserState>;
  SetChatConnectors(a1: string, a2: string, a3: (string)[]): Promise<ChatSession>;
  SetChatMemoryOff(a1: string, a2: boolean): Promise<void>;
  SetChatSkills(a1: string, a2: string, a3: (ChatSkill)[]): Promise<ChatSession>;
  SetConnectorSecret(a1: string, a2: string, a3: string, a4: string): Promise<void>;
  SetCopilotWeb(a1: AgentWebAccess): Promise<void>;
  SetDiagram(a1: string, a2: string): Promise<void>;
  SetFlowAIActions(a1: string, a2: (string)[]): Promise<CoreFlowAIActions>;
  SetFlowTags(a1: string, a2: (string)[]): Promise<(string)[]>;
  SetItemBudget(a1: string, a2: number, a3: number): Promise<CoreStepQueueView>;
  SetKnowledgeTypes(a1: string, a2: (string)[], a3: string): Promise<CoreKBBuildState>;
  SetKnowledgeUse(a1: string, a2: string): Promise<CoreKnowledgeBase>;
  SetPersonaKnowledge(a1: string, a2: string, a3: (string)[]): Promise<(HarnessPersona)[]>;
  SetProjectSecret(a1: string, a2: string, a3: string): Promise<void>;
  SetQueueParallel(a1: string, a2: number): Promise<CoreStepQueueView>;
  SetSecret(a1: string, a2: string): Promise<void>;
  SetSliceAside(a1: number, a2: boolean): Promise<CoreSliceProgress>;
  SetSliceCommands(a1: boolean): Promise<WorkflowWorkflow | null>;
  SetStepQueue(a1: string, a2: string, a3: boolean): Promise<CoreStepQueueView>;
  SetStorage(a1: string): Promise<CoreWorkspaceState>;
  SetTags(a1: string, a2: (string)[]): Promise<Record<string, (string)[]>>;
  SetToolCategory(a1: string, a2: string): Promise<Record<string, CoreToolCategory>>;
  SetToolTags(a1: string, a2: (string)[]): Promise<Record<string, (string)[]>>;
  SetWindowFocused(a1: boolean): Promise<void>;
  SkillVersions(a1: string): Promise<CoreSkillVersionList>;
  SkipBuildCheck(a1: string): Promise<CoreBuildCheck>;
  SliceProgress(): Promise<CoreSliceProgress>;
  SnoozeDashboardAlert(a1: string, a2: string, a3: number): Promise<void>;
  SortKnowledgeItems(a1: string): Promise<CoreKBBuildState>;
  SpecAttention(): Promise<(CoreSpecWaiting)[]>;
  SpecFolders(): Promise<(CoreSpecFolder)[]>;
  SpecHarness(a1: string): Promise<CoreHarnessView>;
  SpecKitInfo(): Promise<SpeckitInfo>;
  SpecProjects(): Promise<(CoreSpecProject)[]>;
  SpecRequirements(a1: string): Promise<CoreSpecReport>;
  StartChatSession(a1: string, a2: Record<string, string>): Promise<ChatSession>;
  SteerRun(a1: string, a2: string): Promise<void>;
  StepEstimate(a1: string): Promise<CoreEstimate>;
  StepQueue(a1: string): Promise<CoreStepQueueView>;
  StopChatMessage(a1: string, a2: string): Promise<void>;
  StopCondense(a1: string): Promise<void>;
  StopConfluence(a1: string): Promise<void>;
  StopFlowRun(a1: string): Promise<void>;
  StopQueue(a1: string): Promise<void>;
  StopSliceLoop(): Promise<WorkflowWorkflow | null>;
  SuggestTrack(a1: string): Promise<CoreTrackSuggestion>;
  SwitchSpecProject(a1: string): Promise<CoreWorkspaceState>;
  SwitchTrack(a1: string): Promise<WorkflowWorkflow | null>;
  Tags(): Promise<Record<string, (string)[]>>;
  TestExtension(a1: ExtensionExtension, a2: string): Promise<ExtensionTestResult>;
  TestExtensionWith(a1: ExtensionExtension, a2: string, a3: (string)[], a4: string): Promise<ExtensionTestResult>;
  ToolArgExamples(a1: string): Promise<(Record<string, unknown>)[]>;
  ToolCategories(): Promise<Record<string, CoreToolCategory>>;
  ToolConnections(): Promise<Record<string, CoreToolConnection>>;
  ToolFromReply(a1: string, a2: ExtensionExtension): Promise<CoreGenTrace>;
  ToolStats(): Promise<Record<string, StoreToolStat>>;
  ToolTags(): Promise<Record<string, (string)[]>>;
  TrackLeads(): Promise<Record<string, CoreStepLead>>;
  TrackRequirements(a1: string): Promise<CoreTrackReqs>;
  TrackWork(a1: string): Promise<CoreTrackWork>;
  TriggerQueue(): Promise<(CoreQueueView)[]>;
  TrustAdminKey(a1: string, a2: string): Promise<void>;
  TryFlowTests(a1: FlowFlow): Promise<(FlowTestResult)[]>;
  TryStepEdit(a1: string, a2: FlowNode): Promise<FlowrunFlowRunState>;
  TryStepFix(a1: CoreStepFix): Promise<FlowrunFlowRunState>;
  TryVersionOnRun(a1: string, a2: string): Promise<FlowrunFlowRunState>;
  UnlockAdmin(a1: string): Promise<CoreAdminStatus>;
  UnlockSecretKey(a1: string): Promise<CoreSecretKeyStatus>;
  UnpinDashboard(a1: CorePin): Promise<void>;
  UntrustAdminKey(a1: string): Promise<void>;
  UpdateChatMemory(a1: string, a2: string, a3: CoreMemoryChange): Promise<MemoryMemory>;
  UpdateLesson(a1: number, a2: string, a3: boolean): Promise<void>;
  UseSkillVersion(a1: string, a2: string): Promise<CoreSkillVersionList>;
  UserPreferences(): Promise<CoreUserPreferences>;
  ValidateFlow(a1: FlowFlow): Promise<(FlowIssue)[]>;
  VersionRuns(a1: string): Promise<(StoreRun)[]>;
  WizardApply(a1: string, a2: string, a3: string): Promise<CoreFlowState>;
  WizardClarify(a1: string, a2: CoreWizardEdit): Promise<CoreWizardSession>;
  WizardDelete(a1: string): Promise<void>;
  WizardDiscard(a1: string, a2: string, a3: boolean): Promise<CoreWizardSession>;
  WizardDraft(a1: string, a2: number, a3: string): Promise<CoreWizardSession>;
  WizardList(): Promise<(CoreWizardSummary)[]>;
  WizardLoad(a1: string): Promise<CoreWizardSession>;
  WizardPlan(a1: string, a2: string): Promise<CoreWizardSession>;
  WizardRevise(a1: string, a2: string, a3: string): Promise<CoreWizardSession>;
  WizardRunDraft(a1: string, a2: string, a3: FlowrunFlowRunOptions): Promise<FlowrunFlowRunState>;
  WizardSaveDraftTest(a1: string, a2: string, a3: FlowDryTest): Promise<CoreWizardSession>;
  WizardStart(a1: string, a2: string): Promise<CoreWizardSession>;
  WizardStartWith(a1: string, a2: string, a3: CoreWizIntent): Promise<CoreWizardSession>;
  WizardUpdate(a1: string, a2: CoreWizardEdit): Promise<CoreWizardSession>;
  WorkAreaSpace(): Promise<CoreWorkAreaSpace>;
  Workflow(): Promise<WorkflowWorkflow | null>;
  WorkflowSpend(): Promise<CoreWorkflowSpend>;
  Works(): Promise<(CoreWorkRef)[]>;
  Workspace(): Promise<CoreWorkspaceState>;
  WriteKnowledgeEntries(a1: string, a2: (string)[]): Promise<CoreKBBuildState>;
}
