<script setup>
// Dialogs and viewers of Files. They belong to neither layout, so an unsaved text
// survives when the window becomes narrow.
import FileDialogs from './FileDialogs.vue'
import PdfViewer from './PdfViewer.vue'
import PhotoViewer from './PhotoViewer.vue'
import TextViewer from './TextViewer.vue'
import VideoViewer from './VideoViewer.vue'
</script>

<template>
  <FileDialogs />
  <PhotoViewer />
  <VideoViewer />
  <PdfViewer />
  <TextViewer />
</template>
