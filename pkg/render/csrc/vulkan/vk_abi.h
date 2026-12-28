#ifndef TIVEN_VK_ABI_H
#define TIVEN_VK_ABI_H

#include "backend_vulkan.h"
#include "../cpu/texture_cache.h"
#include "vk_shaders_spv.h"

#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

/* Minimal ABI-exact Vulkan 1.0, surface, Wayland surface, and swapchain types */
typedef uint32_t VkFlags;
typedef uint32_t VkBool32;
typedef uint64_t VkDeviceSize;
typedef int32_t VkResult;

typedef struct VkInstance_T *VkInstance;
typedef struct VkPhysicalDevice_T *VkPhysicalDevice;
typedef struct VkDevice_T *VkDevice;
typedef struct VkQueue_T *VkQueue;
typedef struct VkCommandBuffer_T *VkCommandBuffer;

typedef uint64_t VkSurfaceKHR;
typedef uint64_t VkSwapchainKHR;
typedef uint64_t VkImage;
typedef uint64_t VkImageView;
typedef uint64_t VkBuffer;
typedef uint64_t VkDeviceMemory;
typedef uint64_t VkCommandPool;
typedef uint64_t VkSemaphore;
typedef uint64_t VkFence;
typedef uint64_t VkSampler;
typedef uint64_t VkShaderModule;
typedef uint64_t VkRenderPass;
typedef uint64_t VkFramebuffer;
typedef uint64_t VkDescriptorSetLayout;
typedef uint64_t VkDescriptorPool;
typedef uint64_t VkDescriptorSet;
typedef uint64_t VkPipelineLayout;
typedef uint64_t VkPipeline;
typedef uint64_t VkPipelineCache;

#define VK_SUCCESS 0
#define VK_SUBOPTIMAL_KHR 1000001003
#define VK_ERROR_OUT_OF_DATE_KHR -1000001004
#define VK_TRUE 1
#define VK_FALSE 0
#define VK_NULL_HANDLE 0ULL
#define VK_WHOLE_SIZE (~0ULL)

#define VK_STRUCTURE_TYPE_APPLICATION_INFO 0
#define VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO 1
#define VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO 2
#define VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO 3
#define VK_STRUCTURE_TYPE_SUBMIT_INFO 4
#define VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO 5
#define VK_STRUCTURE_TYPE_FENCE_CREATE_INFO 8
#define VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO 9
#define VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO 12
#define VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO 14
#define VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO 15
#define VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO 16
#define VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO 18
#define VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE 19
#define VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE 20
#define VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE 22
#define VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE 23
#define VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE 24
#define VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE 26
#define VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE 27
#define VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO 28
#define VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO 30
#define VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO 31
#define VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO 32
#define VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO 33
#define VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO 34
#define VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET 35
#define VK_STRUCTURE_TYPE_FRAMEBUFFER_CREATE_INFO 37
#define VK_STRUCTURE_TYPE_RENDER_PASS_CREATE_INFO 38
#define VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO 39
#define VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO 40
#define VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO 42
#define VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO 43
#define VK_STRUCTURE_TYPE_BUFFER_MEMORY_BARRIER 44
#define VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER 45
#define VK_STRUCTURE_TYPE_SWAPCHAIN_CREATE_INFO_KHR 1000001000
#define VK_STRUCTURE_TYPE_PRESENT_INFO_KHR 1000001001
#define VK_STRUCTURE_TYPE_WAYLAND_SURFACE_CREATE_INFO_KHR 1000006000

#define VK_FORMAT_R8_UNORM 9
#define VK_FORMAT_R8G8B8A8_UNORM 37
#define VK_FORMAT_B8G8R8A8_UNORM 44
#define VK_COLOR_SPACE_SRGB_NONLINEAR 0
#define VK_PRESENT_MODE_IMMEDIATE_KHR 0
#define VK_PRESENT_MODE_MAILBOX_KHR 1
#define VK_PRESENT_MODE_FIFO_KHR 2

#define VK_QUEUE_GRAPHICS_BIT 0x00000001
#define VK_IMAGE_USAGE_TRANSFER_SRC 0x00000001
#define VK_IMAGE_USAGE_TRANSFER_DST 0x00000002
#define VK_IMAGE_USAGE_SAMPLED 0x00000004
#define VK_IMAGE_USAGE_COLOR_ATTACH 0x00000010
#define VK_BUFFER_USAGE_TRANSFER_SRC 0x00000001
#define VK_BUFFER_USAGE_TRANSFER_DST 0x00000002
#define VK_BUFFER_USAGE_STORAGE_BIT 0x00000020
#define VK_SHARING_MODE_EXCLUSIVE 0
#define VK_COMPOSITE_ALPHA_OPAQUE_BIT 0x00000001
#define VK_SURFACE_TRANSFORM_IDENTITY 0x00000001

#define VK_MEMORY_PROPERTY_DEVICE_LOCAL 0x00000001
#define VK_MEMORY_PROPERTY_HOST_VISIBLE 0x00000002
#define VK_MEMORY_PROPERTY_HOST_COHERENT 0x00000004

#define VK_COMMAND_POOL_CREATE_RESET_BIT 0x00000002
#define VK_COMMAND_BUFFER_LEVEL_PRIMARY 0
#define VK_COMMAND_BUFFER_USAGE_ONE_TIME 0x00000001
#define VK_FENCE_CREATE_SIGNALED_BIT 0x00000001

#define VK_IMAGE_LAYOUT_UNDEFINED 0
#define VK_IMAGE_LAYOUT_COLOR_ATTACH_OPT 2
#define VK_IMAGE_LAYOUT_SHADER_READ_OPT 5
#define VK_IMAGE_LAYOUT_TRANSFER_SRC_OPT 6
#define VK_IMAGE_LAYOUT_TRANSFER_DST_OPT 7
#define VK_IMAGE_LAYOUT_PRESENT_SRC_KHR 1000001002
#define VK_IMAGE_ASPECT_COLOR_BIT 0x00000001
#define VK_ACCESS_TRANSFER_READ_BIT 0x00000800
#define VK_ACCESS_SHADER_READ_BIT 0x00000020
#define VK_ACCESS_COLOR_ATTACH_READ_BIT 0x00000080
#define VK_ACCESS_COLOR_ATTACH_WRITE_BIT 0x00000100
#define VK_ACCESS_TRANSFER_WRITE_BIT 0x00001000
#define VK_PIPELINE_STAGE_TOP_OF_PIPE 0x00000001
#define VK_PIPELINE_STAGE_VERTEX_SHADER 0x00000008
#define VK_PIPELINE_STAGE_FRAGMENT_SHADER 0x00000080
#define VK_PIPELINE_STAGE_COLOR_ATTACH_OUT 0x00000400
#define VK_PIPELINE_STAGE_TRANSFER 0x00001000
#define VK_PIPELINE_STAGE_BOTTOM_OF_PIPE 0x00002000
#define VK_QUEUE_FAMILY_IGNORED (~0U)
#define VK_SUBPASS_EXTERNAL (~0U)

#define VK_IMAGE_TYPE_2D 1
#define VK_IMAGE_VIEW_TYPE_2D 1
#define VK_IMAGE_TILING_OPTIMAL 0
#define VK_SAMPLE_COUNT_1_BIT 1
#define VK_SHADER_STAGE_VERTEX_BIT 0x00000001
#define VK_SHADER_STAGE_FRAGMENT_BIT 0x00000010
#define VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP 1
#define VK_DESCRIPTOR_TYPE_STORAGE_BUFFER 7
#define VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST 3
#define VK_POLYGON_MODE_FILL 0
#define VK_CULL_MODE_NONE 0
#define VK_FRONT_FACE_CLOCKWISE 1
#define VK_DYNAMIC_STATE_VIEWPORT 0
#define VK_DYNAMIC_STATE_SCISSOR 1
#define VK_ATTACHMENT_LOAD_OP_LOAD 0
#define VK_ATTACHMENT_LOAD_OP_CLEAR 1
#define VK_ATTACHMENT_LOAD_OP_DONT_CARE 2
#define VK_ATTACHMENT_STORE_OP_STORE 0
#define VK_PIPELINE_BIND_POINT_GRAPHICS 0
#define VK_SUBPASS_CONTENTS_INLINE 0
#define VK_FILTER_NEAREST 0
#define VK_FILTER_LINEAR 1
#define VK_BLEND_FACTOR_ONE 1
#define VK_BLEND_FACTOR_SRC_ALPHA 6
#define VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA 7
#define VK_BLEND_OP_ADD 0
#define VK_SAMPLER_ADDRESS_CLAMP_EDGE 2

typedef struct {
  int32_t x, y;
} VkOffset2D;
typedef struct {
  uint32_t width, height;
} VkExtent2D;
typedef struct {
  uint32_t width, height, depth;
} VkExtent3D;
typedef struct {
  int32_t x, y, z;
} VkOffset3D;
typedef struct {
  VkOffset2D offset;
  VkExtent2D extent;
} VkRect2D;
typedef struct {
  float x, y, width, height, minDepth, maxDepth;
} VkViewport;

typedef struct {
  int32_t sType;
  const void *pNext;
  const char *pApplicationName;
  uint32_t applicationVersion;
  const char *pEngineName;
  uint32_t engineVersion;
  uint32_t apiVersion;
} VkApplicationInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  const VkApplicationInfo *pApplicationInfo;
  uint32_t enabledLayerCount;
  const char *const *ppEnabledLayerNames;
  uint32_t enabledExtensionCount;
  const char *const *ppEnabledExtensionNames;
} VkInstanceCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  void *display;
  void *surface;
} VkWaylandSurfaceCreateInfoKHR;

typedef struct {
  uint32_t apiVersion, driverVersion, vendorID, deviceID;
  int32_t deviceType;
  char deviceName[256];
  uint8_t pipelineCacheUUID[16];
  uint8_t limits_and_sparse[544];
} VkPhysicalDeviceProperties;

typedef struct {
  VkFlags queueFlags;
  uint32_t queueCount;
  uint32_t timestampValidBits;
  VkExtent3D minImageTransferGranularity;
} VkQueueFamilyProperties;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t queueFamilyIndex;
  uint32_t queueCount;
  const float *pQueuePriorities;
} VkDeviceQueueCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t queueCreateInfoCount;
  const VkDeviceQueueCreateInfo *pQueueCreateInfos;
  uint32_t enabledLayerCount;
  const char *const *ppEnabledLayerNames;
  uint32_t enabledExtensionCount;
  const char *const *ppEnabledExtensionNames;
  const void *pEnabledFeatures;
} VkDeviceCreateInfo;

typedef struct {
  uint32_t minImageCount, maxImageCount;
  VkExtent2D currentExtent, minImageExtent, maxImageExtent;
  uint32_t maxImageArrayLayers;
  VkFlags supportedTransforms;
  int32_t currentTransform;
  VkFlags supportedCompositeAlpha, supportedUsageFlags;
} VkSurfaceCapabilitiesKHR;

typedef struct {
  int32_t format, colorSpace;
} VkSurfaceFormatKHR;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  VkSurfaceKHR surface;
  uint32_t minImageCount;
  int32_t imageFormat, imageColorSpace;
  VkExtent2D imageExtent;
  uint32_t imageArrayLayers;
  VkFlags imageUsage;
  int32_t imageSharingMode;
  uint32_t queueFamilyIndexCount;
  const uint32_t *pQueueFamilyIndices;
  int32_t preTransform, compositeAlpha, presentMode;
  VkBool32 clipped;
  VkSwapchainKHR oldSwapchain;
} VkSwapchainCreateInfoKHR;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  VkDeviceSize size;
  VkFlags usage;
  int32_t sharingMode;
  uint32_t queueFamilyIndexCount;
  const uint32_t *pQueueFamilyIndices;
} VkBufferCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  int32_t imageType, format;
  VkExtent3D extent;
  uint32_t mipLevels, arrayLayers, samples;
  int32_t tiling;
  VkFlags usage;
  int32_t sharingMode;
  uint32_t queueFamilyIndexCount;
  const uint32_t *pQueueFamilyIndices;
  int32_t initialLayout;
} VkImageCreateInfo;

typedef struct {
  int32_t r, g, b, a;
} VkComponentMapping;
typedef struct {
  VkFlags aspectMask;
  uint32_t baseMipLevel, levelCount, baseArrayLayer, layerCount;
} VkImageSubresourceRange;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  VkImage image;
  int32_t viewType, format;
  VkComponentMapping components;
  VkImageSubresourceRange subresourceRange;
} VkImageViewCreateInfo;

typedef struct {
  VkDeviceSize size, alignment;
  uint32_t memoryTypeBits;
} VkMemoryRequirements;
typedef struct {
  VkFlags propertyFlags;
  uint32_t heapIndex;
} VkMemoryType;
typedef struct {
  VkDeviceSize size;
  VkFlags flags;
} VkMemoryHeap;
typedef struct {
  uint32_t memoryTypeCount;
  VkMemoryType memoryTypes[32];
  uint32_t memoryHeapCount;
  VkMemoryHeap memoryHeaps[16];
} VkPhysicalDeviceMemoryProperties;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkDeviceSize allocationSize;
  uint32_t memoryTypeIndex;
} VkMemoryAllocateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t queueFamilyIndex;
} VkCommandPoolCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkCommandPool commandPool;
  int32_t level;
  uint32_t commandBufferCount;
} VkCommandBufferAllocateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  const void *pInheritanceInfo;
} VkCommandBufferBeginInfo;

typedef struct {
  VkDeviceSize srcOffset, dstOffset, size;
} VkBufferCopy;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags srcAccessMask, dstAccessMask;
  uint32_t srcQueueFamilyIndex, dstQueueFamilyIndex;
  VkBuffer buffer;
  VkDeviceSize offset, size;
} VkBufferMemoryBarrier;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags srcAccessMask, dstAccessMask;
  int32_t oldLayout, newLayout;
  uint32_t srcQueueFamilyIndex, dstQueueFamilyIndex;
  VkImage image;
  VkImageSubresourceRange subresourceRange;
} VkImageMemoryBarrier;

typedef struct {
  VkFlags aspectMask;
  uint32_t mipLevel, baseArrayLayer, layerCount;
} VkImageSubresourceLayers;
typedef struct {
  VkDeviceSize bufferOffset;
  uint32_t bufferRowLength, bufferImageHeight;
  VkImageSubresourceLayers imageSubresource;
  VkOffset3D imageOffset;
  VkExtent3D imageExtent;
} VkBufferImageCopy;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
} VkSemaphoreCreateInfo;
typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
} VkFenceCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  uint32_t waitSemaphoreCount;
  const VkSemaphore *pWaitSemaphores;
  const VkFlags *pWaitDstStageMask;
  uint32_t commandBufferCount;
  const VkCommandBuffer *pCommandBuffers;
  uint32_t signalSemaphoreCount;
  const VkSemaphore *pSignalSemaphores;
} VkSubmitInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  uint32_t waitSemaphoreCount;
  const VkSemaphore *pWaitSemaphores;
  uint32_t swapchainCount;
  const VkSwapchainKHR *pSwapchains;
  const uint32_t *pImageIndices;
  VkResult *pResults;
} VkPresentInfoKHR;

/* Pipeline / Shader / RenderPass / Descriptor structs */
typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  size_t codeSize;
  const uint32_t *pCode;
} VkShaderModuleCreateInfo;

typedef struct {
  uint32_t binding;
  int32_t descriptorType;
  uint32_t descriptorCount;
  VkFlags stageFlags;
  const VkSampler *pImmutableSamplers;
} VkDescriptorSetLayoutBinding;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t bindingCount;
  const VkDescriptorSetLayoutBinding *pBindings;
} VkDescriptorSetLayoutCreateInfo;

typedef struct {
  int32_t type;
  uint32_t descriptorCount;
} VkDescriptorPoolSize;
typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t maxSets;
  uint32_t poolSizeCount;
  const VkDescriptorPoolSize *pPoolSizes;
} VkDescriptorPoolCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkDescriptorPool descriptorPool;
  uint32_t descriptorSetCount;
  const VkDescriptorSetLayout *pSetLayouts;
} VkDescriptorSetAllocateInfo;

typedef struct {
  VkSampler sampler;
  VkImageView imageView;
  int32_t imageLayout;
} VkDescriptorImageInfo;
typedef struct {
  VkBuffer buffer;
  VkDeviceSize offset;
  VkDeviceSize range;
} VkDescriptorBufferInfo;
typedef struct {
  VkFlags stageFlags;
  uint32_t offset;
  uint32_t size;
} VkPushConstantRange;
typedef struct {
  int32_t sType;
  const void *pNext;
  VkDescriptorSet dstSet;
  uint32_t dstBinding, dstArrayElement;
  uint32_t descriptorCount;
  int32_t descriptorType;
  const VkDescriptorImageInfo *pImageInfo;
  const void *pBufferInfo;
  const void *pTexelBufferView;
} VkWriteDescriptorSet;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  int32_t magFilter, minFilter, mipmapMode;
  int32_t addressModeU, addressModeV, addressModeW;
  float mipLodBias;
  VkBool32 anisotropyEnable;
  float maxAnisotropy;
  VkBool32 compareEnable;
  int32_t compareOp;
  float minLod, maxLod;
  int32_t borderColor;
  VkBool32 unnormalizedCoordinates;
} VkSamplerCreateInfo;

typedef struct {
  VkFlags flags;
  int32_t format;
  uint32_t samples;
  int32_t loadOp, storeOp, stencilLoadOp, stencilStoreOp;
  int32_t initialLayout, finalLayout;
} VkAttachmentDescription;
typedef struct {
  uint32_t attachment;
  int32_t layout;
} VkAttachmentReference;
typedef struct {
  VkFlags flags;
  int32_t pipelineBindPoint;
  uint32_t inputAttachmentCount;
  const VkAttachmentReference *pInputAttachments;
  uint32_t colorAttachmentCount;
  const VkAttachmentReference *pColorAttachments;
  const VkAttachmentReference *pResolveAttachments;
  const VkAttachmentReference *pDepthStencilAttachment;
  uint32_t preserveAttachmentCount;
  const uint32_t *pPreserveAttachments;
} VkSubpassDescription;
typedef struct {
  uint32_t srcSubpass, dstSubpass;
  VkFlags srcStageMask, dstStageMask, srcAccessMask, dstAccessMask, dependencyFlags;
} VkSubpassDependency;
typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t attachmentCount;
  const VkAttachmentDescription *pAttachments;
  uint32_t subpassCount;
  const VkSubpassDescription *pSubpasses;
  uint32_t dependencyCount;
  const VkSubpassDependency *pDependencies;
} VkRenderPassCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  VkRenderPass renderPass;
  uint32_t attachmentCount;
  const VkImageView *pAttachments;
  uint32_t width, height, layers;
} VkFramebufferCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkRenderPass renderPass;
  VkFramebuffer framebuffer;
  VkRect2D renderArea;
  uint32_t clearValueCount;
  const void *pClearValues;
} VkRenderPassBeginInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t setLayoutCount;
  const VkDescriptorSetLayout *pSetLayouts;
  uint32_t pushConstantRangeCount;
  const void *pPushConstantRanges;
} VkPipelineLayoutCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  VkFlags stage;
  VkShaderModule module;
  const char *pName;
  const void *pSpecializationInfo;
} VkPipelineShaderStageCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t vertexBindingDescriptionCount;
  const void *pVertexBindingDescriptions;
  uint32_t vertexAttributeDescriptionCount;
  const void *pVertexAttributeDescriptions;
} VkPipelineVertexInputStateCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  int32_t topology;
  VkBool32 primitiveRestartEnable;
} VkPipelineInputAssemblyStateCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t viewportCount;
  const VkViewport *pViewports;
  uint32_t scissorCount;
  const VkRect2D *pScissors;
} VkPipelineViewportStateCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  VkBool32 depthClampEnable, rasterizerDiscardEnable;
  int32_t polygonMode;
  VkFlags cullMode;
  int32_t frontFace;
  VkBool32 depthBiasEnable;
  float depthBiasConstantFactor, depthBiasClamp, depthBiasSlopeFactor, lineWidth;
} VkPipelineRasterizationStateCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t rasterizationSamples;
  VkBool32 sampleShadingEnable;
  float minSampleShading;
  const uint32_t *pSampleMask;
  VkBool32 alphaToCoverageEnable, alphaToOneEnable;
} VkPipelineMultisampleStateCreateInfo;

typedef struct {
  VkBool32 blendEnable;
  int32_t srcColorBlendFactor, dstColorBlendFactor, colorBlendOp;
  int32_t srcAlphaBlendFactor, dstAlphaBlendFactor, alphaBlendOp;
  VkFlags colorWriteMask;
} VkPipelineColorBlendAttachmentState;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  VkBool32 logicOpEnable;
  int32_t logicOp;
  uint32_t attachmentCount;
  const VkPipelineColorBlendAttachmentState *pAttachments;
  float blendConstants[4];
} VkPipelineColorBlendStateCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t dynamicStateCount;
  const int32_t *pDynamicStates;
} VkPipelineDynamicStateCreateInfo;

typedef struct {
  int32_t sType;
  const void *pNext;
  VkFlags flags;
  uint32_t stageCount;
  const VkPipelineShaderStageCreateInfo *pStages;
  const VkPipelineVertexInputStateCreateInfo *pVertexInputState;
  const VkPipelineInputAssemblyStateCreateInfo *pInputAssemblyState;
  const void *pTessellationState;
  const VkPipelineViewportStateCreateInfo *pViewportState;
  const VkPipelineRasterizationStateCreateInfo *pRasterizationState;
  const VkPipelineMultisampleStateCreateInfo *pMultisampleState;
  const void *pDepthStencilState;
  const VkPipelineColorBlendStateCreateInfo *pColorBlendState;
  const VkPipelineDynamicStateCreateInfo *pDynamicState;
  VkPipelineLayout layout;
  VkRenderPass renderPass;
  uint32_t subpass;
  VkPipeline basePipelineHandle;
  int32_t basePipelineIndex;
} VkGraphicsPipelineCreateInfo;

/* Function pointer typedefs */
typedef void (*PFN_vkVoidFunction)(void);
typedef PFN_vkVoidFunction (*PFN_vkGetInstanceProcAddr)(VkInstance, const char *);
typedef PFN_vkVoidFunction (*PFN_vkGetDeviceProcAddr)(VkDevice, const char *);

typedef VkResult (*PFN_vkCreateInstance)(const VkInstanceCreateInfo *, const void *, VkInstance *);
typedef void (*PFN_vkDestroyInstance)(VkInstance, const void *);
typedef VkResult (*PFN_vkEnumeratePhysicalDevices)(VkInstance, uint32_t *, VkPhysicalDevice *);
typedef void (*PFN_vkGetPhysicalDeviceProperties)(VkPhysicalDevice, VkPhysicalDeviceProperties *);
typedef void (*PFN_vkGetPhysicalDeviceQueueFamilyProperties)(VkPhysicalDevice, uint32_t *,
                                                             VkQueueFamilyProperties *);
typedef void (*PFN_vkGetPhysicalDeviceMemoryProperties)(VkPhysicalDevice,
                                                        VkPhysicalDeviceMemoryProperties *);
typedef VkResult (*PFN_vkCreateDevice)(VkPhysicalDevice, const VkDeviceCreateInfo *, const void *,
                                       VkDevice *);
typedef void (*PFN_vkDestroyDevice)(VkDevice, const void *);
typedef void (*PFN_vkGetDeviceQueue)(VkDevice, uint32_t, uint32_t, VkQueue *);
typedef VkResult (*PFN_vkDeviceWaitIdle)(VkDevice);

typedef VkResult (*PFN_vkCreateWaylandSurfaceKHR)(VkInstance, const VkWaylandSurfaceCreateInfoKHR *,
                                                  const void *, VkSurfaceKHR *);
typedef void (*PFN_vkDestroySurfaceKHR)(VkInstance, VkSurfaceKHR, const void *);
typedef VkResult (*PFN_vkGetPhysicalDeviceSurfaceSupportKHR)(VkPhysicalDevice, uint32_t,
                                                             VkSurfaceKHR, VkBool32 *);
typedef VkResult (*PFN_vkGetPhysicalDeviceSurfaceCapabilitiesKHR)(VkPhysicalDevice, VkSurfaceKHR,
                                                                  VkSurfaceCapabilitiesKHR *);
typedef VkResult (*PFN_vkGetPhysicalDeviceSurfacePresentModesKHR)(VkPhysicalDevice, VkSurfaceKHR,
                                                                  uint32_t *, int32_t *);

typedef VkResult (*PFN_vkCreateSwapchainKHR)(VkDevice, const VkSwapchainCreateInfoKHR *,
                                             const void *, VkSwapchainKHR *);
typedef void (*PFN_vkDestroySwapchainKHR)(VkDevice, VkSwapchainKHR, const void *);
typedef VkResult (*PFN_vkGetSwapchainImagesKHR)(VkDevice, VkSwapchainKHR, uint32_t *, VkImage *);
typedef VkResult (*PFN_vkAcquireNextImageKHR)(VkDevice, VkSwapchainKHR, uint64_t, VkSemaphore,
                                              VkFence, uint32_t *);
typedef VkResult (*PFN_vkQueuePresentKHR)(VkQueue, const VkPresentInfoKHR *);

typedef VkResult (*PFN_vkCreateBuffer)(VkDevice, const VkBufferCreateInfo *, const void *,
                                       VkBuffer *);
typedef void (*PFN_vkDestroyBuffer)(VkDevice, VkBuffer, const void *);
typedef void (*PFN_vkGetBufferMemoryRequirements)(VkDevice, VkBuffer, VkMemoryRequirements *);
typedef VkResult (*PFN_vkCreateImage)(VkDevice, const VkImageCreateInfo *, const void *, VkImage *);
typedef void (*PFN_vkDestroyImage)(VkDevice, VkImage, const void *);
typedef void (*PFN_vkGetImageMemoryRequirements)(VkDevice, VkImage, VkMemoryRequirements *);
typedef VkResult (*PFN_vkBindImageMemory)(VkDevice, VkImage, VkDeviceMemory, VkDeviceSize);
typedef VkResult (*PFN_vkCreateImageView)(VkDevice, const VkImageViewCreateInfo *, const void *,
                                          VkImageView *);
typedef void (*PFN_vkDestroyImageView)(VkDevice, VkImageView, const void *);
typedef VkResult (*PFN_vkAllocateMemory)(VkDevice, const VkMemoryAllocateInfo *, const void *,
                                         VkDeviceMemory *);
typedef void (*PFN_vkFreeMemory)(VkDevice, VkDeviceMemory, const void *);
typedef VkResult (*PFN_vkBindBufferMemory)(VkDevice, VkBuffer, VkDeviceMemory, VkDeviceSize);
typedef VkResult (*PFN_vkMapMemory)(VkDevice, VkDeviceMemory, VkDeviceSize, VkDeviceSize, VkFlags,
                                    void **);
typedef void (*PFN_vkUnmapMemory)(VkDevice, VkDeviceMemory);

typedef VkResult (*PFN_vkCreateSampler)(VkDevice, const VkSamplerCreateInfo *, const void *,
                                        VkSampler *);
typedef void (*PFN_vkDestroySampler)(VkDevice, VkSampler, const void *);
typedef VkResult (*PFN_vkCreateShaderModule)(VkDevice, const VkShaderModuleCreateInfo *,
                                             const void *, VkShaderModule *);
typedef void (*PFN_vkDestroyShaderModule)(VkDevice, VkShaderModule, const void *);
typedef VkResult (*PFN_vkCreateDescriptorSetLayout)(VkDevice,
                                                    const VkDescriptorSetLayoutCreateInfo *,
                                                    const void *, VkDescriptorSetLayout *);
typedef void (*PFN_vkDestroyDescriptorSetLayout)(VkDevice, VkDescriptorSetLayout, const void *);
typedef VkResult (*PFN_vkCreateDescriptorPool)(VkDevice, const VkDescriptorPoolCreateInfo *,
                                               const void *, VkDescriptorPool *);
typedef void (*PFN_vkDestroyDescriptorPool)(VkDevice, VkDescriptorPool, const void *);
typedef VkResult (*PFN_vkAllocateDescriptorSets)(VkDevice, const VkDescriptorSetAllocateInfo *,
                                                 VkDescriptorSet *);
typedef void (*PFN_vkUpdateDescriptorSets)(VkDevice, uint32_t, const VkWriteDescriptorSet *,
                                           uint32_t, const void *);
typedef VkResult (*PFN_vkCreateRenderPass)(VkDevice, const VkRenderPassCreateInfo *, const void *,
                                           VkRenderPass *);
typedef void (*PFN_vkDestroyRenderPass)(VkDevice, VkRenderPass, const void *);
typedef VkResult (*PFN_vkCreateFramebuffer)(VkDevice, const VkFramebufferCreateInfo *, const void *,
                                            VkFramebuffer *);
typedef void (*PFN_vkDestroyFramebuffer)(VkDevice, VkFramebuffer, const void *);
typedef VkResult (*PFN_vkCreatePipelineLayout)(VkDevice, const VkPipelineLayoutCreateInfo *,
                                               const void *, VkPipelineLayout *);
typedef void (*PFN_vkDestroyPipelineLayout)(VkDevice, VkPipelineLayout, const void *);
typedef VkResult (*PFN_vkCreateGraphicsPipelines)(VkDevice, VkPipelineCache, uint32_t,
                                                  const VkGraphicsPipelineCreateInfo *,
                                                  const void *, VkPipeline *);
typedef void (*PFN_vkDestroyPipeline)(VkDevice, VkPipeline, const void *);

typedef VkResult (*PFN_vkCreateCommandPool)(VkDevice, const VkCommandPoolCreateInfo *, const void *,
                                            VkCommandPool *);
typedef void (*PFN_vkDestroyCommandPool)(VkDevice, VkCommandPool, const void *);
typedef VkResult (*PFN_vkAllocateCommandBuffers)(VkDevice, const VkCommandBufferAllocateInfo *,
                                                 VkCommandBuffer *);
typedef VkResult (*PFN_vkResetCommandBuffer)(VkCommandBuffer, VkFlags);
typedef VkResult (*PFN_vkBeginCommandBuffer)(VkCommandBuffer, const VkCommandBufferBeginInfo *);
typedef VkResult (*PFN_vkEndCommandBuffer)(VkCommandBuffer);
typedef void (*PFN_vkCmdPipelineBarrier)(VkCommandBuffer, VkFlags, VkFlags, VkFlags, uint32_t,
                                         const void *, uint32_t, const void *, uint32_t,
                                         const VkImageMemoryBarrier *);
typedef void (*PFN_vkCmdCopyBuffer)(VkCommandBuffer, VkBuffer, VkBuffer, uint32_t,
                                    const VkBufferCopy *);
typedef void (*PFN_vkCmdCopyBufferToImage)(VkCommandBuffer, VkBuffer, VkImage, int32_t, uint32_t,
                                           const VkBufferImageCopy *);
typedef struct {
  VkImageSubresourceLayers srcSubresource;
  VkOffset3D srcOffsets[2];
  VkImageSubresourceLayers dstSubresource;
  VkOffset3D dstOffsets[2];
} VkImageBlit;
typedef void (*PFN_vkCmdBlitImage)(VkCommandBuffer, VkImage, int32_t, VkImage, int32_t, uint32_t,
                                   const VkImageBlit *, int32_t);

typedef void (*PFN_vkCmdBeginRenderPass)(VkCommandBuffer, const VkRenderPassBeginInfo *, int32_t);
typedef void (*PFN_vkCmdEndRenderPass)(VkCommandBuffer);
typedef void (*PFN_vkCmdBindPipeline)(VkCommandBuffer, int32_t, VkPipeline);
typedef void (*PFN_vkCmdSetViewport)(VkCommandBuffer, uint32_t, uint32_t, const VkViewport *);
typedef void (*PFN_vkCmdSetScissor)(VkCommandBuffer, uint32_t, uint32_t, const VkRect2D *);
typedef void (*PFN_vkCmdBindDescriptorSets)(VkCommandBuffer, int32_t, VkPipelineLayout, uint32_t,
                                            uint32_t, const VkDescriptorSet *, uint32_t,
                                            const uint32_t *);
typedef void (*PFN_vkCmdDraw)(VkCommandBuffer, uint32_t, uint32_t, uint32_t, uint32_t);
typedef void (*PFN_vkCmdPushConstants)(VkCommandBuffer, VkPipelineLayout, VkFlags, uint32_t,
                                       uint32_t, const void *);

typedef VkResult (*PFN_vkCreateSemaphore)(VkDevice, const VkSemaphoreCreateInfo *, const void *,
                                          VkSemaphore *);
typedef void (*PFN_vkDestroySemaphore)(VkDevice, VkSemaphore, const void *);
typedef VkResult (*PFN_vkCreateFence)(VkDevice, const VkFenceCreateInfo *, const void *, VkFence *);
typedef void (*PFN_vkDestroyFence)(VkDevice, VkFence, const void *);
typedef VkResult (*PFN_vkWaitForFences)(VkDevice, uint32_t, const VkFence *, VkBool32, uint64_t);
typedef VkResult (*PFN_vkResetFences)(VkDevice, uint32_t, const VkFence *);
typedef VkResult (*PFN_vkQueueSubmit)(VkQueue, uint32_t, const VkSubmitInfo *, VkFence);

#define VK_MAX_IMG_SLOTS 64

typedef struct {
  uint32_t tid;
  uint32_t ver;
  int w, h;
  int initialized;
  VkImage img;
  VkDeviceMemory mem;
  VkImageView view;
  VkDescriptorSet desc_set[3];
} VkTexSlot;

struct VkWaylandCtx {
  void *lib;
  VkInstance instance;
  VkPhysicalDevice phys;
  VkDevice device;
  VkQueue queue;
  uint32_t qfamily;
  VkSurfaceKHR surface;
  VkSwapchainKHR swapchain;
  VkImage images[8];
  VkImageView image_views[8];
  VkFramebuffer framebuffers[8];
  uint32_t image_count;
  int width, height;
  int vsync;
  int32_t fmt;

  /* Double-buffered staging ring (2 frames in flight) */
  VkBuffer staging_buf[3];
  VkDeviceMemory staging_mem[3];
  void *staging_ptr[3];
  size_t staging_size;

  /* Persistent GPU texture + SPIR-V Graphics Pipeline */
  int has_pipeline;
  int canvas_initialized;
  VkImage canvas_img;
  VkDeviceMemory canvas_mem;
  VkImageView canvas_view;
  VkSampler sampler;
  VkDescriptorSetLayout desc_layout;
  VkDescriptorPool desc_pool;
  VkDescriptorSet desc_set;
  VkRenderPass render_pass;
  VkRenderPass render_pass_load;
  VkPipelineLayout pipe_layout;
  VkPipeline pipeline;

  /* Instanced SDF + glyph atlas GPU pipeline (64B VkGpuInstance + multi-image cache) */
  int has_sdf_pipeline;
  VkDescriptorSetLayout sdf_desc_layout;
  VkDescriptorPool sdf_desc_pool;
  VkDescriptorSet sdf_desc_set[3];
  VkPipelineLayout sdf_pipe_layout;
  VkPipeline sdf_pipeline;
  VkBuffer sdf_buf[3];
  VkDeviceMemory sdf_mem[3];
  void *sdf_ptr[3];
  VkBuffer sdf_stage_buf[3];
  VkDeviceMemory sdf_stage_mem[3];
  void *sdf_stage_ptr[3];
  size_t sdf_size;
  int sdf_is_device_local;
  int sdf_is_rebar;
  int32_t present_mode;
  uint64_t swap_img_gen[8];
  uint64_t frame_gen;
  struct {
    int x0, y0, x1, y1, valid;
  } dirty_hist[8];
  uint8_t *cull_buf;
  int cull_cap;
  char mode_desc[64];
  VkSampler font_sampler;
  VkImage font_img;
  VkDeviceMemory font_mem;
  VkImageView font_view;
  int font_w, font_h;
  int font_initialized;
  uint64_t font_ver;
  VkImage img_tex;
  VkDeviceMemory img_mem;
  VkImageView img_view;
  int img_w, img_h;
  int img_initialized;
  uint32_t img_tid;
  VkTexSlot tex_cache[VK_MAX_IMG_SLOTS];
  uint32_t tex_evict_cursor;
  /* Dual-Pass Hardware Kawase Backdrop Blur (UI_CMD_GLASS) */
  int swapchain_can_copy;
  int has_kawase;
  VkRenderPass kawase_rp;
  VkDescriptorSetLayout kawase_desc_layout;
  VkDescriptorPool kawase_desc_pool;
  VkDescriptorSet kawase_desc_set[2];
  VkPipelineLayout kawase_pipe_layout;
  VkPipeline kawase_pipeline;
  VkImage blur_img[2];
  VkDeviceMemory blur_mem[2];
  VkImageView blur_view[2];
  VkFramebuffer blur_fb[2];
  int blur_w, blur_h;
  int blur_initialized;

  VkCommandPool cmd_pool;
  VkCommandBuffer cmd_buf[3];
  VkSemaphore sem_avail[3];
  VkSemaphore sem_done[8];
  VkFence fence[3];
  uint32_t frame_slot;
  char dev_name[280];

  /* Function pointers */
  PFN_vkGetInstanceProcAddr get_inst_proc;
  PFN_vkGetDeviceProcAddr get_dev_proc;
  PFN_vkDestroyInstance destroy_instance;
  PFN_vkDestroySurfaceKHR destroy_surface;
  PFN_vkDestroyDevice destroy_device;
  PFN_vkDeviceWaitIdle device_wait_idle;
  PFN_vkGetPhysicalDeviceSurfaceCapabilitiesKHR get_surf_caps;
  PFN_vkGetPhysicalDeviceSurfacePresentModesKHR get_surf_modes;
  PFN_vkGetPhysicalDeviceMemoryProperties get_mem_props;

  PFN_vkCreateSwapchainKHR create_swapchain;
  PFN_vkDestroySwapchainKHR destroy_swapchain;
  PFN_vkGetSwapchainImagesKHR get_swapchain_images;
  PFN_vkAcquireNextImageKHR acquire_next;
  PFN_vkQueuePresentKHR queue_present;

  PFN_vkCreateBuffer create_buf;
  PFN_vkDestroyBuffer destroy_buf;
  PFN_vkGetBufferMemoryRequirements get_buf_reqs;
  PFN_vkCreateImage create_img;
  PFN_vkDestroyImage destroy_img;
  PFN_vkGetImageMemoryRequirements get_img_reqs;
  PFN_vkBindImageMemory bind_img_mem;
  PFN_vkCreateImageView create_img_view;
  PFN_vkDestroyImageView destroy_img_view;
  PFN_vkAllocateMemory alloc_mem;
  PFN_vkFreeMemory free_mem;
  PFN_vkBindBufferMemory bind_buf_mem;
  PFN_vkMapMemory map_mem;
  PFN_vkUnmapMemory unmap_mem;

  PFN_vkCreateSampler create_sampler;
  PFN_vkDestroySampler destroy_sampler;
  PFN_vkCreateShaderModule create_shader;
  PFN_vkDestroyShaderModule destroy_shader;
  PFN_vkCreateDescriptorSetLayout create_desc_layout;
  PFN_vkDestroyDescriptorSetLayout destroy_desc_layout;
  PFN_vkCreateDescriptorPool create_desc_pool;
  PFN_vkDestroyDescriptorPool destroy_desc_pool;
  PFN_vkAllocateDescriptorSets alloc_desc_sets;
  PFN_vkUpdateDescriptorSets update_desc_sets;
  PFN_vkCreateRenderPass create_render_pass;
  PFN_vkDestroyRenderPass destroy_render_pass;
  PFN_vkCreateFramebuffer create_fb;
  PFN_vkDestroyFramebuffer destroy_fb;
  PFN_vkCreatePipelineLayout create_pipe_layout;
  PFN_vkDestroyPipelineLayout destroy_pipe_layout;
  PFN_vkCreateGraphicsPipelines create_gfx_pipes;
  PFN_vkDestroyPipeline destroy_pipe;

  PFN_vkCreateCommandPool create_cmd_pool;
  PFN_vkDestroyCommandPool destroy_cmd_pool;
  PFN_vkAllocateCommandBuffers alloc_cmd_bufs;
  PFN_vkResetCommandBuffer reset_cmd_buf;
  PFN_vkBeginCommandBuffer begin_cmd_buf;
  PFN_vkEndCommandBuffer end_cmd_buf;
  PFN_vkCmdPipelineBarrier cmd_barrier;
  PFN_vkCmdCopyBuffer cmd_copy_buf;
  PFN_vkCmdCopyBufferToImage cmd_copy_buf_img;
  PFN_vkCmdBlitImage cmd_blit_img;
  PFN_vkCmdBeginRenderPass cmd_begin_rp;
  PFN_vkCmdEndRenderPass cmd_end_rp;
  PFN_vkCmdBindPipeline cmd_bind_pipe;
  PFN_vkCmdSetViewport cmd_set_vp;
  PFN_vkCmdSetScissor cmd_set_scissor;
  PFN_vkCmdBindDescriptorSets cmd_bind_desc;
  PFN_vkCmdDraw cmd_draw;
  PFN_vkCmdPushConstants cmd_push_const;

  PFN_vkCreateSemaphore create_sem;
  PFN_vkDestroySemaphore destroy_sem;
  PFN_vkCreateFence create_fence;
  PFN_vkDestroyFence destroy_fence;
  PFN_vkWaitForFences wait_fences;
  PFN_vkResetFences reset_fences;
  PFN_vkQueueSubmit queue_submit;
};

#endif /* TIVEN_VK_ABI_H */
