import axios from "axios";

const API_BASE_URL =
  import.meta.env.VITE_API_URL ||
  (import.meta.env.PROD ? "/api/v1" : "http://localhost:8080/api/v1");

export const apiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 45000,
  headers: {
    "Content-Type": "application/json",
  },
});

// Attach Bearer token from localStorage
apiClient.interceptors.request.use((config) => {
  const token = localStorage.getItem("peerlearn_token");
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

apiClient.interceptors.response.use(
  (response) => response.data,
  (error) => {
    const errorPayload = error.response?.data?.error || {
      code: "NETWORK_ERROR",
      message: error.message || "Koneksi ke server gagal",
    };
    return Promise.reject({ ...errorPayload, status: error.response?.status });
  },
);

export const systemApi = {
  getHealth: () => apiClient.get("/health"),
};

export const authApi = {
  register: (payload) => apiClient.post("/auth/register", payload),
  login: (payload) => apiClient.post("/auth/login", payload),
  getMe: () => apiClient.get("/auth/me"),
  forgotPassword: (email) => apiClient.post("/auth/forgot-password", { email }),
  resetPassword: (payload) => apiClient.post("/auth/reset-password", payload),
  requestEmailVerification: () => apiClient.post("/auth/verify-email/request"),
  confirmEmailVerification: (token) =>
    apiClient.post("/auth/verify-email/confirm", { token }),
};

export const userApi = {
  updateProfile: (payload) => apiClient.put("/users/profile", payload),
  getSkills: () => apiClient.get("/skills"),
  updateSkills: (skills) => apiClient.post("/users/skills", { skills }),
  addCustomSkill: (payload) => apiClient.post("/users/skills/custom", payload),
  searchUsers: (q) => apiClient.get("/users/search", { params: { q } }),
  getPublicProfile: (userId) => apiClient.get(`/users/${userId}/public`),
  verifySKPI: (userId) => apiClient.get(`/skpi/${userId}/verify`),
};

export const groupApi = {
  list: (params) => apiClient.get("/groups", { params }),
  adminList: (params) => apiClient.get("/admin/groups", { params }),
  adminReview: (id, payload) =>
    apiClient.patch(`/admin/groups/${id}/review`, payload),
  getRecommendations: () => apiClient.get("/groups/recommendations"),
  getByID: (id) => apiClient.get(`/groups/${id}`),
  create: (payload) => apiClient.post("/groups", payload),
  update: (id, payload) => apiClient.put(`/groups/${id}`, payload),
  updateStatus: (id, status) =>
    apiClient.patch(`/groups/${id}/status`, { status }),
  addCoHost: (groupId, userId) =>
    apiClient.post(`/groups/${groupId}/cohosts`, { user_id: userId }),
  removeCoHost: (groupId, userId) =>
    apiClient.delete(`/groups/${groupId}/cohosts/${userId}`),
  getMaterials: (groupId) => apiClient.get(`/groups/${groupId}/materials`),
  addMaterial: (groupId, payload) =>
    apiClient.post(`/groups/${groupId}/materials`, payload),
  deleteMaterial: (groupId, materialId) =>
    apiClient.delete(`/groups/${groupId}/materials/${materialId}`),
  getMembers: (id) => apiClient.get(`/groups/${id}/members`),
  getFeedbacks: (id) => apiClient.get(`/groups/${id}/feedbacks`),
  getMessages: (groupId) => apiClient.get(`/groups/${groupId}/messages`),
  sendMessage: (groupId, message, replyToMessageId = null) =>
    apiClient.post(`/groups/${groupId}/messages`, {
      message,
      ...(replyToMessageId ? { reply_to_message_id: replyToMessageId } : {}),
    }),
  toggleReaction: (groupId, messageId, emoji) =>
    apiClient.post(`/groups/${groupId}/messages/${messageId}/reactions`, { emoji }),
  togglePinMessage: (groupId, messageId) =>
    apiClient.post(`/groups/${groupId}/messages/${messageId}/pin`),
  resolveMapLink: (url) => apiClient.post("/groups/resolve-map-link", { url }),
};

export const membershipApi = {
  join: (groupId) => apiClient.post(`/groups/${groupId}/join`),
  updateStatus: (membershipId, status) =>
    apiClient.patch(`/memberships/${membershipId}/status`, { status }),
  getMySessions: () => apiClient.get("/my-sessions"),
};

export const engagementApi = {
  createFeedback: (groupId, payload) =>
    apiClient.post(`/groups/${groupId}/feedback`, payload),
  createReport: (payload) => apiClient.post("/reports", payload),
  listReports: () => apiClient.get("/admin/reports"),
  resolveReport: (id, status) =>
    apiClient.patch(`/admin/reports/${id}`, { status }),
  listModeration: () => apiClient.get("/admin/moderation/reports"),
  moderateUser: (id, payload) =>
    apiClient.patch(`/admin/users/${id}/moderation`, payload),
};

export const supportApi = {
  getMyThread: () => apiClient.get("/support/my-thread"),
  sendStudentMessage: (payload) => apiClient.post("/support/messages", payload),
  adminListThreads: (params) =>
    apiClient.get("/admin/support/threads", { params }),
  adminGetMessages: (threadId) =>
    apiClient.get(`/admin/support/threads/${threadId}/messages`),
  adminReply: (threadId, payload) =>
    apiClient.post(`/admin/support/threads/${threadId}/messages`, payload),
  adminUpdateStatus: (threadId, status) =>
    apiClient.patch(`/admin/support/threads/${threadId}/status`, { status }),
};

export const notificationApi = {
  list: (params) => apiClient.get("/notifications", { params }),
  markRead: (id) => apiClient.patch(`/notifications/${id}/read`),
  markAllRead: () => apiClient.patch("/notifications/read-all"),
};

export const studyRequestApi = {
  list: (params) => apiClient.get("/study-requests", { params }),
  create: (payload) => apiClient.post("/study-requests", payload),
  toggleVote: (requestId) => apiClient.post(`/study-requests/${requestId}/vote`),
};
