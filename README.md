# 🖋️ Insight Hub — AI-Powered Community Blogging Platform

A full-stack blogging platform with **real-time chat**, an **AI assistant powered by RAG (Retrieval-Augmented Generation)**, social features, and multi-provider OAuth — built with Go, React, and Python.

> Write blogs → AI indexes them as vectors → Users ask questions → AI answers using your community's content.

## 🏗️ Architecture

```
┌─────────────────┐     HTTP      ┌──────────────────┐     Firestore   ┌──────────────┐
│  React + Vite   │ ──────────▶  │   Go + Gin API   │ ──────────────▶ │   Firestore  │
│  (Frontend)     │ ◀──────────  │   (Port 6969)    │ ◀────────────── │   (NoSQL DB) │
└─────────────────┘              └──────┬─────┬─────┘                 └──────────────┘
                                        │     │
                                WebSocket│     │ Redis Queue
                                        │     │
                              ┌─────────▼┐   ┌▼───────────────┐       ┌──────────────┐
                              │  gRPC    │   │ Python Worker  │──────▶│   Qdrant     │
                              │  Chat    │   │ (AI Service)   │       │  (Vector DB) │
                              │  Server  │   └───────┬────────┘       └──────────────┘
                              │ (:50051) │           │
                              └──────────┘           │ API Call
                                                     ▼
                                            ┌──────────────────┐
                                            │   Groq LLM API   │
                                            │ (gpt-oss-120b)   │
                                            └──────────────────┘
```

## ✨ Features

- **AI-Powered RAG Assistant**: Ask questions → AI searches your community's blogs via vector similarity and answers using an LLM
- **Real-Time Chat**: gRPC-powered messaging with online status, read receipts, and message editing
- **Multi-Provider Auth**: Email/Password, Google OAuth, and GitHub OAuth
- **Blog Management**: Full CRUD with categories, tags, likes, views, and comments
- **Social Network**: Follow system with event-driven notifications (follow, like, comment, new blog)
- **Smart Priority Queue**: User AI queries are prioritized over background embedding jobs via Redis sorted sets
- **Vector Search**: Every blog is automatically chunked, embedded, and stored in Qdrant for semantic search
- **Self-Hosted AI Option**: Run your own LLM via vLLM (Qwen2.5-3B) instead of Groq API
- **Performance Profiling**: Built-in pprof + flamegraph generation via Docker profile
- **Dark Mode UI**: Premium design with glassmorphism, Framer Motion animations, and shadcn/ui components

## 🚀 Quick Start

### Prerequisites

- [Docker & Docker Compose](https://docs.docker.com/get-docker/)
- [Node.js & npm](https://nodejs.org/) (for frontend dev)
- [Go 1.25+](https://go.dev/dl/) (for backend dev without Docker)
- [Groq API Key](https://console.groq.com/) (free tier available)
- [Google Cloud Project](https://console.cloud.google.com/) with Firestore enabled + OAuth credentials
- [GitHub OAuth App](https://github.com/settings/developers) (optional, for GitHub login)

### Setup

```bash
# 1. Clone the repository
git clone https://github.com/prachin77/insight-hub.git
cd insight-hub

# 2. Create your environment file
cp .env.example .env

# 3. Edit .env and fill in your API keys (see Environment Variables below)

# 4. Place your Firebase credentials at Backend/db/Firebase_Credentials.json

# 5. Start all services (uses Groq API for AI)
make up

# 6. Start the frontend dev server (in a separate terminal)
make frontend
```

### Access

| Service | URL |
|---------|-----|
| Frontend | http://localhost:5173 |
| Backend API | http://localhost:6969 |
| Health Check | http://localhost:6969/health |
| Qdrant Dashboard | http://localhost:6333/dashboard |

## 🛠️ Development

### Useful Commands

```bash
# ─── Start / Stop ──────────────────────────────────────────
make up                # Start backend stack (Go + Redis + Qdrant + AI worker)
make up-local          # Start with self-hosted LLM (requires NVIDIA GPU)
make down              # Stop all services gracefully
make restart           # Restart all services
make clean             # Stop + remove all containers & volumes (fresh start)

# ─── Frontend ──────────────────────────────────────────────
make frontend          # Start Vite dev server with hot-reload
make frontend-build    # Build production frontend bundle
make frontend-install  # Install npm dependencies

# ─── Backend (local, no Docker) ───────────────────────────
make server            # Run Go backend locally
make proto             # Regenerate gRPC protobuf files

# ─── Observability ─────────────────────────────────────────
make logs              # Tail logs from all services
make logs-server       # Tail logs from Go server only
make logs-ai           # Tail logs from Python AI worker only
make status            # Show status of all containers
make health            # Hit the /health endpoint

# ─── Profiling ─────────────────────────────────────────────
make profile           # Start with pprof profiling + flamegraph UI
make profile-down      # Stop profiling services

# ─── Maintenance ───────────────────────────────────────────
make build             # Rebuild all Docker images (no cache)
make test              # Run frontend tests
make lint              # Run frontend linter
```

### Local Development (without Docker)

**Backend**
```bash
cd Backend
cp .env.example .env       # Edit with your config
go mod download
go run .
```

**Frontend**
```bash
npm install
npm run dev
```

**AI Service**
```bash
cd Backend/ai-ask
pip install uv
uv sync
uv run python main.py
```

## 📁 Project Structure

```
insight-hub/
├── src/                              # React Frontend (TypeScript)
│   ├── pages/                        # Page components
│   │   ├── Index.tsx                  #   Home / landing page
│   │   ├── SignIn.tsx / SignUp.tsx     #   Auth pages
│   │   ├── BlogDetails.tsx            #   Single blog view
│   │   ├── CreateBlog.tsx             #   Blog editor (create + edit)
│   │   ├── Messages.tsx               #   Real-time chat
│   │   ├── Notifications.tsx          #   Notification center
│   │   ├── Profile.tsx                #   User profile
│   │   └── Explore.tsx                #   Browse / discover blogs
│   ├── components/                   # Reusable UI components
│   │   ├── ui/                        #   shadcn/ui primitives
│   │   ├── layout/                    #   Layout wrappers
│   │   └── ProtectedRoute.tsx         #   Auth guard
│   ├── contexts/                     # React context providers
│   │   ├── AuthContext.tsx            #   Auth state management
│   │   └── UnreadMessagesContext.tsx   #   Unread message badge
│   └── hooks/                        # Custom React hooks
│
├── Backend/                          # Go Backend
│   ├── main.go                       # Entry point (Gin + gRPC startup)
│   ├── handlers/                     # HTTP route handlers
│   │   ├── auth.go                    #   Register, Login, Google/GitHub OAuth
│   │   ├── blog_handlers.go           #   Blog CRUD + likes/views/comments
│   │   ├── ai_handlers.go            #   AI assistant endpoint
│   │   └── notification_handlers.go   #   Follow + notification endpoints
│   ├── models/                       # Data structures (Firestore models)
│   ├── db/                           # Database access layer
│   │   ├── init.go                    #   Firestore + Redis + Qdrant init
│   │   ├── auth_db.go                 #   User CRUD
│   │   ├── blogs_db.go               #   Blog CRUD + pagination
│   │   ├── chat_db.go                 #   Chat message persistence
│   │   ├── follow_db.go              #   Follow system
│   │   ├── notifications_db.go        #   Notification storage
│   │   └── redis.go                   #   Redis priority queue IPC
│   ├── chat/                         # Real-time chat system
│   │   ├── Chat_Backend/server.go     #   gRPC server implementation
│   │   └── Chat_Handlers/handlers.go  #   HTTP → gRPC bridge + WebSocket
│   ├── middleware/middleware.go       # CORS middleware
│   ├── proto/messaging.proto         # gRPC service definition (Protobuf)
│   ├── utils/utils.go                # JWT, config loading, auth cookies
│   ├── ai-ask/                       # Python AI Microservice
│   │   ├── main.py                    #   Entry point
│   │   ├── redis_server.py            #   Redis worker + RAG pipeline
│   │   ├── llm.py                     #   Groq LLM wrapper
│   │   ├── qdrant_db.py              #   Vector store operations
│   │   └── backfill.py                #   Startup embedding sync
│   └── Makefile                      # Backend-specific commands
│
├── Dockerfile                        # Multi-stage Go build
├── compose.yaml                      # Docker Compose (7 services, 3 profiles)
├── Makefile                          # Top-level project commands
├── .env.example                      # Environment variable template
└── package.json                      # Frontend dependencies
```

## 🔑 Environment Variables

| Variable | Description | Required |
|----------|-------------|----------|
| `SERVER_PORT` | Go backend server port | Yes |
| `REDIS_URL` | Redis connection address (e.g., `redis:6379`) | Yes |
| `REDIS_CHANNEL` | Redis sorted set name for job queue | Yes |
| `QDRANT_URL` | Qdrant HTTP URL (e.g., `http://qdrant:6333`) | Yes |
| `QDRANT_gRPC_URL` | Qdrant gRPC URL (e.g., `qdrant:6334`) | Yes |
| `QDRANT_COLLECTION` | Qdrant collection name for blog vectors | Yes |
| `GROQ_API` | Your Groq API key for LLM inference | Yes |
| `EMBEDDING_MODEL_NAME` | FastEmbed model name (e.g., `BAAI/bge-base-en-v1.5`) | Yes |
| `BACKEND_URL` | Internal backend URL for AI worker (e.g., `http://server:6969`) | Yes |
| `GOOGLE_CLIENT_ID` | Google OAuth Client ID | Yes |
| `GITHUB_CLIENT_ID` | GitHub OAuth App Client ID | Optional |
| `GITHUB_CLIENT_SECRET` | GitHub OAuth App Client Secret | Optional |
| `GITHUB_CALLBACK_URL` | GitHub OAuth callback URL | Optional |
| `FRONTEND_URL` | Frontend URL for CORS and OAuth redirects | Yes |
| `JWT_SECRET` | Secret key for signing JWT tokens | Yes |
| `VITE_GOOGLE_CLIENT_ID` | Google Client ID (exposed to frontend) | Yes |
| `VITE_GITHUB_CLIENT_ID` | GitHub Client ID (exposed to frontend) | Optional |
| `HF_TOKEN` | HuggingFace token (only for self-hosted vLLM mode) | Optional |
| `VLLM_URL` | vLLM server URL (only for self-hosted mode) | Optional |

## 🐳 Docker Compose Profiles

| Profile | Command | Services | Use Case |
|---------|---------|----------|----------|
| `model_api` | `make up` | Redis, Qdrant, Go Server, Python AI Worker (Groq) | **Default** — Uses Groq API for AI |
| `model_local` | `make up-local` | Redis, Qdrant, Go Server, Python AI Worker, vLLM (GPU) | Self-hosted LLM on NVIDIA GPU |
| `server_profile` | `make profile` | Redis, Qdrant, Go Server (pprof), Flamegraph UI | Performance profiling |

## 🧪 Tech Stack

| Layer | Technologies |
|-------|-------------|
| **Frontend** | React 18, TypeScript, Vite, Tailwind CSS, shadcn/ui, Radix UI, Framer Motion, React Router v6, TanStack Query, React Hook Form + Zod |
| **Backend** | Go 1.25, Gin, gRPC + Protobuf, golang-jwt |
| **AI Service** | Python 3, FastEmbed, Groq API, Qdrant Client |
| **Databases** | Firestore (primary), Redis (message queue), Qdrant (vector DB) |
| **Auth** | Google OAuth, GitHub OAuth, Email/Password, HttpOnly Cookies |
| **DevOps** | Docker, Docker Compose (multi-profile), pprof + Flamegraph |

## 📄 License

MIT
