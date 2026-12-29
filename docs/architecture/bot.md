# bot2/ Architecture - ML Training Framework

This document is split into topic files in [`bot/`](bot/). Start at the [architecture
index](README.md), which says where to look for each task.

## Topic files

- [bot2 overview, directory tree and data flow](bot/overview.md)
- [Data models](bot/data-models.md)
- [Training enemies of the quest](bot/quest-training.md)
- [Gym environment](bot/gym.md)
- [Training orchestration, self-play and opponents](bot/training.md)
- [Evaluation](bot/evaluation.md)
- [Model registry and metrics](bot/registry.md)
- [Game client, bots and Bot Service](bot/bots-and-service.md)
- [Enemies of live games](bot/enemy-service.md)
- [CLI, configuration and dashboard](bot/cli-and-config.md)

## Where each section went

Each heading of the old single file, in its old order, with the topic file that holds it now.

- [Project Summary](bot/overview.md#project-summary)
- [Directory Structure](bot/overview.md#directory-structure)
- Core Components (its sections went to several files)
  - [Learner (Stable-Baselines3)](bot/overview.md#learner-stable-baselines3)
  - [Data Models (`models/`)](bot/data-models.md)
    - [Game Constants (`models/constants.py`)](bot/data-models.md#constants-modelsconstantspy)
    - [Game State (`models/game_state.py`)](bot/data-models.md#state-of-a-room-modelsgame_statepy)
    - [API Models (`models/api.py`)](bot/data-models.md#api-models-modelsapipy)
    - [WebSocket Models (`models/websocket.py`)](bot/data-models.md#websocket-models-modelswebsocketpy)
  - [Game Client (`client/`)](bot/bots-and-service.md#game-client-client)
  - [Gymnasium Environments (`gym/`)](bot/gym.md#gymnasium-environments-gym)
    - [Stepped vector environment (`gym/stepped_env.py`)](bot/gym.md#stepped-vector-environment-gymstepped_envpy)
    - [Opponents](bot/training.md#opponents)
  - [Training Orchestration (`training/`)](bot/training.md#training-orchestration-training)
    - [Main Orchestrator (`training/orchestrator.py`)](bot/training.md#main-orchestrator-trainingorchestratorpy)
    - [Configuration (`training/orchestrator_config.py`)](bot/training.md#configuration-trainingorchestrator_configpy)
    - [Self-Play (`training/self_play.py`)](bot/training.md#self-play-trainingself_playpy)
    - [Evaluation (`training/policy_rollout.py`)](bot/evaluation.md#evaluation-trainingpolicy_rolloutpy)
    - [Model Registry (`training/registry/`)](bot/registry.md#model-registry-trainingregistry)
    - [Metrics Logging (`training/metrics/`)](bot/registry.md#metrics-logging-trainingmetrics)
  - [Bot Implementations (`bots/`)](bot/bots-and-service.md#bot-implementations-bots)
  - [Bot Service (`service/`)](bot/bots-and-service.md#bot-service-service)
  - [Configuration (`config/`)](bot/cli-and-config.md#configuration-config)
  - [CLI (`cli/`)](bot/cli-and-config.md#cli-cli)
  - [Dashboard (`dashboard/`)](bot/cli-and-config.md#dashboard-dashboard)
- [Data Flow](bot/overview.md#data-flow)
  - [Training Loop](bot/overview.md#training-loop)
  - [Environment Step](bot/overview.md#environment-step)
  - [Self-Play](bot/overview.md#self-play)
- [Key Defaults](bot/overview.md#key-defaults)
- [Key Patterns](bot/overview.md#key-patterns)
- [Dependencies](bot/overview.md#dependencies)
- [Extension Points](bot/overview.md#extension-points)
