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
      name: "🆓 Pollinations AI (Miễn phí)",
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
      name: "🆓 Pollinations AI (Miễn phí)",
      models: ["flux", "nanobanana-pro", "gpt-image", "seedream", "z-image-turbo"],
    },
    {
      id: "aihorde",
      name: "🆓 AI Horde (Miễn phí - Cộng đồng)",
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
      name: "🆓 Pollinations AI (Miễn phí & Trả phí)",
      models: [
        "wan-fast",
        "ltx-2",
        "nova-reel",
        "seedance",
        "seedance-pro",
        "p-video",
        "grok-video-pro",
        "wan",
        "veo",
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
