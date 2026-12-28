# AI-Enhanced Fitness and Nutrition Tracking System

Full-stack FYP project for an AI-assisted fitness and nutrition decision-support platform.

## Stack

- Frontend: React, TypeScript, Vite
- Backend: Go, Gin, GORM
- Database: MySQL
- Cache: Redis
- Recommendations: rule-based by default, with an optional OpenAI-compatible provider

## Project Structure

```text
backend/    Go REST API, domain models, analytics, mock AI recommendation
frontend/   React dashboard and module forms
docs/       Proposal and UML diagrams
tools/      Local documentation tooling
```

## Start Services

```powershell
docker compose up -d mysql redis
```

## Run Backend

```powershell
cd backend
go mod tidy
go run ./cmd/api
```

Backend API: `http://localhost:8080/api`

The Docker MySQL service is exposed on host port `13306` to avoid conflicts with a locally installed MySQL server and Windows reserved port ranges.

## Run Frontend

PowerShell may block `npm.ps1`, so use `npm.cmd`:

```powershell
cd frontend
npm.cmd install
npm.cmd run dev
```

Frontend: `http://localhost:5173`

## Current Implementation

- User registration and login with JWT
- Auth session support with Redis-backed logout and `/auth/me`
- Profile creation/update
- Exercise reference data CRUD
- Food reference data CRUD
- Workout session CRUD with training volume indicators
- Meal log CRUD with macro calculation
- Body record CRUD
- Goal CRUD with feasibility checks, generated milestones, status updates, and milestone completion
- Dashboard weekly/monthly summary with Redis cache support
- Persistable analytics snapshots
- Analytics indicators for progressive overload, muscle-group balance, macro ratios, nutrition gaps, meal quality, calorie status, and 7-day weight moving average
- Mock AI recommendation flow with structured prompt context, safety validation, and feedback CRUD
- OpenAI-compatible recommendations with output validation and provider failure handling
- Saved suitability feedback and measurable goals inform the next recommendation of the same type
- Reusable meal templates, date-scoped journals and multiple exercises per workout
- Targets versus logged progress, daily charts, category-based workout energy estimates, and a heuristic weight direction
- Optional external-model commentary in manually generated reports
- Daily, weekly, monthly, and custom progress reports with HTML and PDF download
- Optional automatic reports for the last completed calendar week and month
- Admin role guard for reference data and user role management
- AI recommendation rate limiting with Redis

## AI Provider

The default provider is `mock`. To enable an OpenAI-compatible API, run the API from `backend` and set these values in its ignored `.env` or in the process environment. Process variables take precedence.

```text
AI_PROVIDER=openai_compatible
AI_API_KEY=your-api-key
AI_BASE_URL=https://api.openai.com/v1
AI_MODEL=gpt-4o-mini
AI_RATE_LIMIT_PER_HOUR=10
```

Keep the API key out of Git and the frontend. The external provider receives weekly indicators and the previous suitability choice. Free-text feedback stays in the application's database. The built-in validation covers response structure and blocked phrases.

When a live provider is configured, select **Include AI commentary** on a manual report. The API sends the selected period's aggregate metrics and target comparisons. Scheduled reports use the calculated summary. Model errors leave the report available with its calculated findings.

## Reports and Verification

- Enable automatic reports in the Reports screen. The server checks at startup and hourly. It generates up to one report for the latest completed Monday-to-Sunday week and one for the last completed calendar month, using the server's local time. Manual reports still support custom ranges.
- The dashboard and reports show days with meal logs. An incomplete period has no estimated calorie balance. For complete periods, the label compares the average daily balance against the application's reference band. A day with a meal entry may still be partially logged.
- Workout energy uses representative [Adult Compendium conditioning activities](https://pacompendium.com/conditioning-exercise/) and a [sports activity proxy](https://pacompendium.com/sports/) for ages 19–59. The calculation is `MET × 3.5 × weightKg × minutes / 200`. It estimates gross energy, is reported separately from TDEE, and depends on the category and profile weight rather than measured effort. Weight outlook is an unvalidated rule-based signal using recent recorded weights and logging coverage.
- Goal comparisons select one active goal per supported metric by priority and creation date. Session targets scale to the selected range. Nutrition compares daily averages only when every day has a logged meal. Use Goals to enter `sessions_per_week`, `calories_per_day`, `protein_g_per_day`, `carbs_g_per_day`, `fat_g_per_day` or absolute `weight_kg` targets.
- Run `go test ./...` in `backend` and `npm.cmd run build` in `frontend`.
- For the HTTP integration test, point `FYP_TEST_MYSQL_DSN` at a dedicated, empty MySQL database and run `go test -count=1 ./internal/server` in `backend`. The test creates synthetic accounts and data. It uses an in-process Redis test server and exercises log validation, analytics, account isolation, goals, recommendations and report downloads.

## API Coverage

```text
POST   /api/auth/register
POST   /api/auth/login
GET    /api/auth/me
POST   /api/auth/logout

GET    /api/profile
PUT    /api/profile

GET    /api/workouts/exercises
POST   /api/workouts/exercises
GET    /api/workouts/exercises/:id
PUT    /api/workouts/exercises/:id
DELETE /api/workouts/exercises/:id
GET    /api/workouts
POST   /api/workouts
GET    /api/workouts/:id
PUT    /api/workouts/:id
DELETE /api/workouts/:id

GET    /api/nutrition/foods
POST   /api/nutrition/foods
GET    /api/nutrition/foods/:id
PUT    /api/nutrition/foods/:id
DELETE /api/nutrition/foods/:id
GET    /api/nutrition/meals
POST   /api/nutrition/meals
GET    /api/nutrition/meals/:id
PUT    /api/nutrition/meals/:id
DELETE /api/nutrition/meals/:id
GET    /api/nutrition/templates
POST   /api/nutrition/templates
POST   /api/nutrition/templates/:id/log
DELETE /api/nutrition/templates/:id

GET    /api/body-records
POST   /api/body-records
GET    /api/body-records/:id
PUT    /api/body-records/:id
DELETE /api/body-records/:id

GET    /api/goals
POST   /api/goals
GET    /api/goals/:id
PUT    /api/goals/:id
PATCH  /api/goals/:id/status
PATCH  /api/goals/:id/milestones/:milestoneId
DELETE /api/goals/:id

GET    /api/dashboard/summary?period=weekly|monthly&persist=true|false
GET    /api/dashboard/snapshots

GET    /api/recommendations
POST   /api/recommendations/generate
GET    /api/recommendations/:id
DELETE /api/recommendations/:id
GET    /api/recommendations/:id/feedback
POST   /api/recommendations/:id/feedback

GET    /api/reports
POST   /api/reports/generate
GET    /api/reports/:id
GET    /api/reports/:id/download?format=html|pdf
GET    /api/reports/schedule
GET    /api/reports/options
PUT    /api/reports/schedule
DELETE /api/reports/:id

GET    /api/admin/users
GET    /api/admin/users/:id
PATCH  /api/admin/users/:id/role
POST   /api/admin/workouts/exercises
PUT    /api/admin/workouts/exercises/:id
DELETE /api/admin/workouts/exercises/:id
POST   /api/admin/nutrition/foods
PUT    /api/admin/nutrition/foods/:id
DELETE /api/admin/nutrition/foods/:id
```
