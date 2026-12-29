import type { AIServiceType } from "@/types/ai";

export interface ProviderConfig {
  id: string;
  name: string;
  models: string[];
  disabled?: boolean;
}

// Single source of truth for AI provider & model definitions shared across dialogs/views.
export const providerConfigs: Record<AIServiceType, ProviderConfig[]> = {
  text: [
    {
      id: "openai",
      name: "OpenAI",
      models: ["gpt-5.2", "gemini-3-flash-preview"],
    },
    {
      id: "pollinations",
      name: "🆓 Pollinations AI (Free)",
      models: ["openai", "qwen", "mistral", "llama"],
    },
    {
      id: "chatfire",
      name: "Chatfire",
      models: [
        "gemini-3-flash-preview",
        "claude-sonnet-4-5-20250929",
        "doubao-seed-1-8-251228",
      ],
    },
    {
      id: "gemini",
      name: "Google Gemini",
      models: ["gemini-2.5-pro", "gemini-3-flash-preview"],
    },
  ],
  image: [
    {
      id: "volcengine",
      name: "VolcEngine (Doubao)",
      models: ["doubao-seedream-4-5-251128", "doubao-seedream-4-0-250828"],
    },
    {
      id: "chatfire",
      name: "Chatfire",
      models: ["nano-banana-pro", "doubao-seedream-4-5-251128"],
    },
    {
      id: "gemini",
      name: "Google Gemini",
      models: ["gemini-3-pro-image-preview"],
    },
    { id: "openai", name: "OpenAI", models: ["dall-e-3", "dall-e-2"] },
    {
      id: "pollinations",
      name: "🆓 Pollinations AI (Free & Ref-Image)",
      models: [
        "flux",
        "black-forest-labs/flux-3-image-klein",
        "qwen/qwen-image-2.1",
        "meta/muse-image-2",
        "black-forest-labs/flux-3-1-image",
        "qwen/qwen-image-2.1-turbo",
        "bytedance/seedream-5.0-flash",
        "nanobanana-pro",
        "gpt-image",
        "seedream",
        "z-image-turbo",
      ],
    },
    {
      id: "aihorde",
      name: "🆓 AI Horde (Free - Community)",
      models: ["SDXL", "stable_diffusion", "Deliberate", "DreamShaper"],
    },
  ],
  video: [
    {
      id: "volces",
      name: "VolcEngine (Doubao)",
      models: [
        "doubao-seedance-1-5-pro-251215",
        "doubao-seedance-1-0-lite-i2v-250428",
        "doubao-seedance-1-0-lite-t2v-250428",
        "doubao-seedance-1-0-pro-250528",
        "doubao-seedance-1-0-pro-fast-251015",
      ],
    },
    {
      id: "chatfire",
      name: "Chatfire",
      models: [
        "doubao-seedance-1-5-pro-251215",
        "doubao-seedance-1-0-lite-i2v-250428",
        "doubao-seedance-1-0-lite-t2v-250428",
        "doubao-seedance-1-0-pro-250528",
        "doubao-seedance-1-0-pro-fast-251015",
        "sora-2",
        "sora-2-pro",
      ],
    },
    {
      id: "minimax",
      name: "MiniMax Hailuo",
      models: [
        "MiniMax-Hailuo-2.3",
        "MiniMax-Hailuo-2.3-Fast",
        "MiniMax-Hailuo-02",
      ],
    },
    { id: "openai", name: "OpenAI", models: ["sora-2", "sora-2-pro"] },
    {
      id: "pollinations",
      name: "🆓 Pollinations AI (Secret Key sk_)",
      models: [
        "alibaba/wan-2.2-fast",
        "heygen/heygen-video-1",
        "prunaai/p-video",
        "bytedance/seedance-1-pro-fast",
        "alibaba/happywan",
        "lightricks/ltx-2.5-fast",
        "x-ai/grok-imagine-video-1.5-lite",
        "minimax/minimax-h3",
        "alibaba/wan-3.0",
        "bytedance/seedance-2.0-fast",
        "google/veo-3.1-fast",
        "kwaivgi/kling-v3.0-std",
        "alibaba/wan-2.6",
        "bytedance/seedance-2.0",
      ],
    },
    {
      id: "huggingface",
      name: "🤗 Hugging Face (Free Inference)",
      models: [
        "genmo/mochi-1-preview",
        "stabilityai/stable-video-diffusion-img2vid-xt",
      ],
    },
    {
      id: "json2video",
      name: "🎞️ JSON2Video (Render API)",
      models: ["default"],
    },
    {
      id: "fal",
      name: "⚡ fal.ai (Multi-model Queue)",
      models: [
        "fal-ai/wan/v2.1/text-to-video",
        "fal-ai/wan-i2v",
        "fal-ai/ltx-video",
        "fal-ai/kling-video/v2.1/master/image-to-video",
        "fal-ai/minimax/hailuo-02/standard/image-to-video",
        "fal-ai/veo3",
      ],
    },
    {
      id: "comfyui",
      name: "🆓 ComfyUI (Self-hosted / Local GPU)",
      models: ["wan2.1", "ltx-video", "cogvideox", "hunyuan-video"],
    },
    {
      id: "runway",
      name: "Runway",
      models: ["gen3a_turbo"],
    },
    {
      id: "pika",
      name: "Pika",
      models: ["pika-1.5"],
    },
  ],
};
