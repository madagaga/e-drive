<script setup lang="ts">
import Icon from './Icon.vue'
</script>

<template>
  <div class="auth">
    <section class="hero" aria-hidden="true">
      <div class="mosaic">
        <span v-for="n in 16" :key="n" class="tile" :class="`t${n}`" />
      </div>
      <div class="brand">
        <span class="logo"><Icon name="logo" /></span>
        <span class="wordmark">e-drive</span>
      </div>
      <div class="pitch">
        <span class="headline">Your files and photos, at home.</span>
        <span class="lede">
          Hosted on your own hardware. Your files stay readable on disk, even without the app.
        </span>
      </div>
    </section>
    <main class="main">
      <div class="card">
        <slot />
        <div class="secure">
          <Icon name="lock" :size="15" />
          Two-factor authentication required
        </div>
      </div>
    </main>
  </div>
</template>

<style scoped>
.auth {
  display: flex;
  flex-wrap: wrap;
  min-height: 100%;
  background: var(--color-bg);
}
.hero {
  position: relative;
  display: flex;
  flex: 1 1 420px;
  flex-direction: column;
  justify-content: space-between;
  min-height: 280px;
  padding: 40px 48px;
  overflow: hidden;
  background: var(--color-hero);
  color: #ffffff;
}
.mosaic {
  position: absolute;
  top: -40px;
  right: -80px;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  width: 560px;
  transform: rotate(-8deg);
  opacity: 0.38;
}
.tile {
  border-radius: 10px;
  background: linear-gradient(180deg, var(--c1) 0 58%, var(--c2) 58% 100%);
  aspect-ratio: 3 / 4;
}
.t2,
.t7,
.t9,
.t12,
.t14 {
  aspect-ratio: 1 / 1;
}
.t3,
.t5,
.t8,
.t10,
.t13,
.t16 {
  aspect-ratio: 4 / 3;
}
.t1,
.t11 {
  --c1: #c9d8e3;
  --c2: #7e8f7a;
}
.t2,
.t12 {
  --c1: #e9c9a8;
  --c2: #9c6b4e;
}
.t3,
.t13 {
  --c1: #d5dde0;
  --c2: #5b6b73;
}
.t4,
.t14 {
  --c1: #f0e2c6;
  --c2: #c7a27a;
}
.t5,
.t15 {
  --c1: #b9c7b0;
  --c2: #55684e;
}
.t6,
.t16 {
  --c1: #e4d3e0;
  --c2: #8c6e86;
}
.t7 {
  --c1: #f3c7a0;
  --c2: #3f5e6e;
}
.t8 {
  --c1: #dce6ec;
  --c2: #b9c4cb;
}
.t9 {
  --c1: #a7bcc9;
  --c2: #3d5566;
}
.t10 {
  --c1: #f3d9c1;
  --c2: #6e7f5a;
}
.brand {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
}
.logo {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  background: #ffffff;
  color: #0c3b37;
}
.wordmark {
  font-family: var(--font-display);
  font-size: 22px;
  font-weight: 600;
}
.pitch {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-width: 440px;
}
.headline {
  font-family: var(--font-display);
  font-size: 44px;
  font-weight: 700;
  line-height: 1.05;
  letter-spacing: -0.025em;
}
.lede {
  font-size: 15px;
  line-height: 1.55;
  color: #cde6e1;
}
.main {
  display: flex;
  flex: 1 1 520px;
  align-items: center;
  justify-content: center;
  padding: 40px 24px;
}
.card {
  display: flex;
  flex-direction: column;
  gap: 22px;
  width: 100%;
  max-width: 420px;
}
.secure {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: 16px;
  border-top: 1px solid var(--color-border-ctl);
  color: var(--color-text-muted);
  font-size: 12px;
}
.secure :deep(.icon) {
  color: var(--color-accent-text);
}
</style>
